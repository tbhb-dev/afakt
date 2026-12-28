// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The tool behind @afakt_rules_tokens//:defs.bzl. It reads a DTCG 2025.10
// resolver document and the token files it names with Terrazzo's parser,
// pinned in this module:
//
//   check <resolver> <options>      tokens_test: every file, every permutation
//   css <tree> <resolver> <out> <options>  tokens_css: CSS custom properties
//   values <tree> <resolver> <json> <mjs> <options>  tokens_values: resolved values
//   bundle <tree> <resolver> <out> <options>  tokens_bundle: standalone resolver
//   radix <outdir> <scale>...       radix_palettes: DTCG files from @radix-ui/colors
//
// <options> is one JSON object, which the rules write.
//
// Every problem is reported as `file: problem`, with the file relative to
// the directory the command runs in. Terrazzo itself reports a resolver's
// tokens against one document it merges in memory, whose line numbers match
// no file, so the checks that can name a file (types, aliases, cycles,
// missing tokens) run here first, over the files as written, and Terrazzo's
// own resolution runs last as a backstop.

import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, relative, resolve, sep } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import * as radixColors from "@radix-ui/colors";
import {
  build,
  defineConfig,
  Logger,
  lintRunner,
  parse,
  RECOMMENDED_CONFIG,
} from "@terrazzo/parser";
import cssPlugin from "@terrazzo/plugin-css";
import { makeCSSVar, transformCSSValue } from "@terrazzo/token-tools/css";
import Color from "colorjs.io";

// The $type values Terrazzo parses: the DTCG 2025.10 types plus Terrazzo's
// boolean, link and string.
const TYPES = new Set([
  "border",
  "boolean",
  "color",
  "cubicBezier",
  "dimension",
  "duration",
  "fontFamily",
  "fontWeight",
  "gradient",
  "link",
  "number",
  "shadow",
  "string",
  "strokeStyle",
  "transition",
  "typography",
]);

// Terrazzo's recommended rules: every value well-formed for its type, and
// names in kebab case. Warnings fail the check too. DTCG's dimension has
// only px and rem; the other units are CSS's, for sizes relative to the
// text or the viewport.
const LINT_RULES = {
  ...RECOMMENDED_CONFIG,
  "core/valid-dimension": [
    "error",
    { allowedUnits: ["px", "em", "rem", "ch", "vw", "vh", "dvh"] },
  ],
};

const ALIAS = /^\{([^{}]+)\}$/;

// A logger that throws on an error, as Terrazzo's does, and also on a
// warning, so a warning fails the check. The message is plain text; the
// rules set NO_COLOR.
class StrictLogger extends Logger {
  warn(...entries) {
    super.warn(...entries);
    this.error(...entries);
  }
}

// The running command, such as "tokens check", for the closing line.
let commandName = "tokens";

// Prints each problem and a closing count, which tokens_test's output guard
// accepts as well as the success line, then exits.
function fail(problems) {
  for (const problem of problems) {
    console.error(problem);
  }
  const noun = problems.length === 1 ? "problem" : "problems";
  console.error(`${commandName}: ${problems.length} ${noun}`);
  process.exit(1);
}

function label(input) {
  const entries = Object.entries(input);
  return entries.length === 0
    ? "the default contexts"
    : entries.map(([name, context]) => `${name}=${context}`).join(", ");
}

// Reads only local files under the directory the command runs in: a $ref
// to anything else would make the result depend on the network or on files
// that aren't inputs.
function makeReq(root) {
  return async (src) => {
    if (src.protocol !== "file:") {
      throw new Error(
        `${src.href} isn't a local file; tokens read only the files in srcs`,
      );
    }
    const path = fileURLToPath(src);
    const rel = relative(root, path);
    if (rel.startsWith("..") || rel.startsWith(sep)) {
      throw new Error(`${path} is outside the tree of srcs`);
    }
    try {
      return readFileSync(path, "utf8");
    } catch {
      throw new Error(`${rel} isn't among the srcs`);
    }
  };
}

// The resolver's pieces, as written: each set and each modifier context
// with the files (or inline groups) it merges, in resolution order.
class Resolution {
  constructor(resolverPath) {
    this.root = process.cwd();
    this.path = resolverPath;
    this.rel = relative(this.root, resolve(resolverPath));
    this.url = pathToFileURL(resolve(resolverPath));
    this.problems = [];
    this.files = new Map();
    // Inline token groups, as {where, tokens}, linted like files.
    this.inline = [];
    try {
      this.doc = JSON.parse(readFileSync(resolverPath, "utf8"));
    } catch (error) {
      fail([`${this.rel}: ${error.message}`]);
    }
    if (this.doc === null || typeof this.doc !== "object") {
      fail([`${this.rel}: a resolver document is a JSON object`]);
    }
    this.order = [];
    for (const item of this.doc.resolutionOrder ?? []) {
      const entry = this.lookup(item);
      if (entry) {
        this.order.push(entry);
      }
    }
  }

  // A resolutionOrder entry, either inline or a `#/sets/x` or
  // `#/modifiers/x` reference, as {type, name, sources | contexts}.
  lookup(item) {
    let node = item;
    let name = item?.name;
    const ref = item?.$ref;
    if (typeof ref === "string") {
      const match = /^#\/(sets|modifiers)\/([^/]+)$/.exec(ref);
      if (!match) {
        return null;
      }
      node = this.doc[match[1]]?.[match[2]];
      name = match[2];
      if (!node) {
        return null;
      }
      return match[1] === "sets"
        ? {
            type: "set",
            name,
            sources: this.sources(node.sources, `set ${name}`),
          }
        : this.modifier(name, node);
    }
    if (item?.type === "modifier") {
      return this.modifier(name, item);
    }
    return {
      type: "set",
      name,
      sources: this.sources(item?.sources, `set ${name}`),
    };
  }

  modifier(name, node) {
    const contexts = {};
    for (const [context, sources] of Object.entries(node.contexts ?? {})) {
      contexts[context] = this.sources(
        sources,
        `modifier ${name}, context ${context}`,
      );
    }
    if (Object.keys(contexts).length === 0) {
      this.problems.push(
        `${this.rel}: modifier ${name} has no contexts; give it at least one`,
      );
    }
    return { type: "modifier", name, contexts, default: node.default };
  }

  // Each source as {file, tokens}: a referenced file, relative to the
  // resolver, or an inline group, attributed to the resolver itself.
  sources(list, where) {
    return (Array.isArray(list) ? list : []).map((source, i) => {
      const ref = source?.$ref;
      if (typeof ref !== "string" || ref.startsWith("#")) {
        if (!ref) {
          this.inline.push({
            where: `${where}, source ${i + 1}`,
            tokens: source,
          });
        }
        return { file: this.rel, tokens: ref ? {} : source };
      }
      const [path] = ref.split("#");
      const url = new URL(path, this.url);
      const file =
        url.protocol === "file:"
          ? relative(this.root, fileURLToPath(url))
          : url.href;
      return { file, url, tokens: this.read(file, url) };
    });
  }

  read(file, url) {
    if (!this.files.has(file)) {
      let tokens = {};
      if (url.protocol !== "file:") {
        this.problems.push(
          `${this.rel}: ${url.href} isn't a local file; tokens read only the files in srcs`,
        );
      } else if (file.startsWith("..")) {
        this.problems.push(`${this.rel}: ${file} is outside the tree of srcs`);
      } else {
        try {
          tokens = JSON.parse(readFileSync(fileURLToPath(url), "utf8"));
        } catch (error) {
          this.problems.push(
            error.code === "ENOENT"
              ? `${this.rel}: ${file} isn't among the srcs`
              : `${file}: ${error.message}`,
          );
        }
      }
      this.files.set(file, tokens);
    }
    return this.files.get(file);
  }

  // Every permutation: the product of each modifier's contexts.
  permutations() {
    let inputs = [{}];
    for (const entry of this.order) {
      if (entry.type !== "modifier") {
        continue;
      }
      const next = [];
      for (const input of inputs) {
        for (const context of Object.keys(entry.contexts)) {
          next.push({ ...input, [entry.name]: context });
        }
      }
      inputs = next;
    }
    return inputs;
  }

  // The tokens one permutation defines: id -> {file, value, type}, the last
  // file in resolution order winning, as the resolver merges them.
  tokens(input) {
    const tokens = new Map();
    for (const entry of this.order) {
      const sources =
        entry.type === "set"
          ? entry.sources
          : entry.contexts[input[entry.name]];
      for (const source of sources ?? []) {
        walk(source.tokens, [], undefined, (id, token, type) => {
          tokens.set(id, { file: source.file, value: token.$value, type });
        });
      }
    }
    return tokens;
  }
}

// Calls visit(id, token, inheritedType) for each token (an object with
// $value) in a group, depth first. A group's own token, $root, has the
// group's id, as in Terrazzo.
function walk(group, path, type, visit) {
  if (group === null || typeof group !== "object" || Array.isArray(group)) {
    return;
  }
  const groupType = typeof group.$type === "string" ? group.$type : type;
  if ("$value" in group) {
    visit(path.join("."), group, groupType);
    return;
  }
  for (const [key, child] of Object.entries(group)) {
    if (key === "$root") {
      walk(child, path, groupType, visit);
    } else if (!key.startsWith("$")) {
      walk(child, [...path, key], groupType, visit);
    }
  }
}

// The id a value refers to when it is one curly-brace alias. {a.$root} and
// {a} both name group a's own token.
function aliasOf(value) {
  const match = typeof value === "string" ? ALIAS.exec(value) : null;
  return match?.[1].replace(/\.\$root$/, "");
}

// The ids a value refers to through curly-brace aliases, at any depth.
function aliasesIn(value, found = []) {
  if (typeof value === "string") {
    const id = aliasOf(value);
    if (id) {
      found.push(id);
    }
  } else if (value !== null && typeof value === "object") {
    for (const child of Object.values(value)) {
      aliasesIn(child, found);
    }
  }
  return found;
}

// Problems reported once per file and message, with the permutations that
// show them.
class Problems {
  constructor() {
    this.byKey = new Map();
  }

  add(file, message, input) {
    const key = `${file}\u0000${message}`;
    if (!this.byKey.has(key)) {
      this.byKey.set(key, { file, message, inputs: [] });
    }
    if (input) {
      this.byKey.get(key).inputs.push(input);
    }
  }

  list(total) {
    return [...this.byKey.values()].map(({ file, message, inputs }) => {
      const where =
        inputs.length === 0 || inputs.length === total
          ? ""
          : ` (when ${inputs.map(label).join("; ")})`;
      return `${file}: ${message}${where}`;
    });
  }

  get size() {
    return this.byKey.size;
  }
}

// One document through Terrazzo's parser and linter, aliases unresolved.
// core/valid-font-weight takes a typography token's aliased fontWeight for a
// bad value unless partialAliasOf names it, which only resolving sets, so it
// is set here. The parsed token has just a getter for it: lint a copy.
async function lint(input, config, req) {
  const logger = new StrictLogger();
  const { tokens, sources } = await parse([input], {
    config,
    logger,
    req,
    resolveAliases: false,
    skipLint: true,
  });
  for (const [id, token] of Object.entries(tokens)) {
    const fontWeight =
      token.$type === "typography" &&
      aliasOf(token.originalValue?.$value?.fontWeight);
    if (fontWeight) {
      tokens[id] = { ...token, partialAliasOf: { fontWeight } };
    }
  }
  await lintRunner({ tokens, sources, config, logger });
}

// Each token file through Terrazzo's parser and linter on its own, without
// resolving aliases, which may point into other files: a schema or type
// error then names the file it is in.
async function checkFiles(resolution, config) {
  const problems = [];
  const req = makeReq(resolution.root);
  for (const [file, tokens] of resolution.files) {
    if (file.startsWith("..") || /^[a-z]+:/.test(file)) {
      continue;
    }
    if (Object.keys(tokens).length === 0) {
      continue;
    }
    const url = pathToFileURL(join(resolution.root, file));
    try {
      await lint(
        { filename: url, src: readFileSync(url, "utf8") },
        config,
        req,
      );
    } catch (error) {
      problems.push(`${file}: ${error.message}`);
    }
  }
  // The resolver's inline groups, each parsed as a document of its own and
  // named by where it sits in the resolver.
  for (const [i, { where, tokens }] of resolution.inline.entries()) {
    if (tokens === null || typeof tokens !== "object") {
      problems.push(`${resolution.rel}: ${where} isn't a token group`);
      continue;
    }
    try {
      await lint(
        {
          filename: new URL(`${resolution.url.href}.inline-${i + 1}.json`),
          src: JSON.stringify(tokens),
        },
        config,
        req,
      );
    } catch (error) {
      problems.push(`${resolution.rel} (${where}): ${error.message}`);
    }
  }
  return problems;
}

// The checks that name a file: each token's $type, each alias's target,
// cycles, and tokens that one permutation defines and another lacks.
function checkStructure(resolution, inputs) {
  const problems = new Problems();
  const perInput = inputs.map((input) => resolution.tokens(input));
  // Each id, with the permutations that define it.
  const definedIn = new Map();
  perInput.forEach((tokens, i) => {
    for (const id of tokens.keys()) {
      if (!definedIn.has(id)) {
        definedIn.set(id, []);
      }
      definedIn.get(id).push(i);
    }
  });

  // A token one permutation lacks comes first: the aliases to it that then
  // fail follow from it.
  perInput.forEach((tokens, i) => {
    for (const [id, defining] of definedIn) {
      if (!tokens.has(id)) {
        problems.add(...missing(resolution, id, i, inputs, perInput, defining));
      }
    }
  });
  perInput.forEach((tokens, i) => {
    const input = inputs[i];
    for (const [id, token] of tokens) {
      const isAlias =
        typeof token.value === "string" && ALIAS.test(token.value);
      if (token.type !== undefined && !TYPES.has(token.type)) {
        problems.add(
          token.file,
          `${id} has $type ${JSON.stringify(token.type)}, which isn't a DTCG type`,
          input,
        );
      } else if (token.type === undefined && !isAlias) {
        problems.add(
          token.file,
          `${id} has no $type, on the token or a group above it`,
          input,
        );
      }
      for (const ref of aliasesIn(token.value)) {
        if (!tokens.has(ref)) {
          problems.add(
            token.file,
            `${id} refers to {${ref}}, which no token defines`,
            input,
          );
        }
      }
    }
    for (const cycle of cycles(tokens)) {
      const first = tokens.get(cycle[0]);
      problems.add(
        first.file,
        `alias cycle: ${cycle.join(" -> ")} -> ${cycle[0]}`,
        input,
      );
    }
  });
  return problems.list(inputs.length);
}

// Who to blame for a token that permutation i lacks. When a permutation
// that differs from it in one modifier defines the token, the blame goes
// to this permutation's files for that modifier's context.
function missing(resolution, id, i, inputs, perInput, defining) {
  const input = inputs[i];
  for (const j of defining) {
    const other = inputs[j];
    const differing = Object.keys(input).filter((n) => input[n] !== other[n]);
    if (differing.length !== 1) {
      continue;
    }
    const [name] = differing;
    const entry = resolution.order.find(
      (e) => e.type === "modifier" && e.name === name,
    );
    const files = [...new Set(entry.contexts[input[name]].map((s) => s.file))];
    return [
      files.join(", ") || resolution.rel,
      `${name} ${input[name]} lacks ${id}, which ${perInput[j].get(id).file} defines for ${name} ${other[name]}`,
      input,
    ];
  }
  const j = defining[0];
  return [
    resolution.rel,
    `${id} is missing, which ${perInput[j].get(id).file} defines when ${label(inputs[j])}`,
    input,
  ];
}

// The alias cycles among tokens, each as the ids around it, found once.
function cycles(tokens) {
  const found = [];
  const done = new Set();
  for (const start of tokens.keys()) {
    const path = [];
    const onPath = new Map();
    let id = start;
    while (id !== undefined && tokens.has(id) && !done.has(id)) {
      if (onPath.has(id)) {
        found.push(path.slice(onPath.get(id)));
        break;
      }
      onPath.set(id, path.length);
      path.push(id);
      id = aliasOf(tokens.get(id).value);
    }
    for (const seen of path) {
      done.add(seen);
    }
  }
  return found;
}

// Loads the resolver with Terrazzo and resolves every permutation, after
// the checks that name a file. Returns what tokens_css builds from.
async function load(resolverPath) {
  const resolution = new Resolution(resolverPath);
  const cwd = pathToFileURL(`${resolution.root}/`);
  const config = defineConfig(
    { lint: { rules: LINT_RULES } },
    { cwd, logger: new StrictLogger() },
  );
  const inputs = resolution.permutations();
  const problems = [
    ...resolution.problems,
    ...(await checkFiles(resolution, config)),
  ];
  if (problems.length === 0) {
    problems.push(...checkStructure(resolution, inputs));
  }
  if (problems.length > 0) {
    fail(problems);
  }

  config.permutationLimit = Math.max(config.permutationLimit, inputs.length);
  const logger = new StrictLogger();
  let parsed;
  try {
    parsed = await parse(
      [{ filename: resolution.url, src: readFileSync(resolverPath, "utf8") }],
      { config, logger, req: makeReq(resolution.root), skipLint: true },
    );
  } catch (error) {
    fail([`${resolution.rel}: ${error.message}`]);
  }
  if (!parsed.resolver?.source) {
    fail([`${resolution.rel}: not a DTCG resolver document`]);
  }
  const resolved = [];
  for (const input of inputs) {
    try {
      resolved.push({ input, tokens: parsed.resolver.apply(input) });
    } catch (error) {
      problems.push(
        `${resolution.rel}: when ${label(input)}: ${error.message}`,
      );
    }
  }
  if (problems.length > 0) {
    fail(problems);
  }
  return { resolution, config, parsed, resolved };
}

// DTCG color spaces by colorjs.io's ids, where the two differ.
const COLOR_SPACE_IDS = {
  "a98-rgb": "a98rgb",
  "display-p3": "p3",
  "prophoto-rgb": "prophoto",
  xyz: "xyz-d65",
};

// DTCG writes a component that a color doesn't have, such as a gray's hue,
// as "none", which colorjs.io takes as null.
function toColor(value) {
  return new Color(
    COLOR_SPACE_IDS[value.colorSpace] ?? value.colorSpace,
    value.components.map((c) => (c === "none" ? null : c)),
    value.alpha ?? 1,
  );
}

function colorHex(value) {
  return toColor(value).to("srgb").toString({ format: "hex", collapse: false });
}

// The CSS serializers use Color.js's compact hex inside composite values.
function expandHex(css) {
  return css.replace(/#[\da-f]{3,4}\b/gi, (hex) =>
    hex.replace(/[\da-f]/gi, "$&$&"),
  );
}

function writeOutput(path, contents) {
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, contents);
}

function valueCSS(token, tokens) {
  const alias = token.aliasChain?.at(-1);
  if (alias) {
    // Terrazzo leaves a whole-token alias to 0 unresolved.
    return valueCSS(tokens[alias], tokens);
  }
  if (token.$type === "color") {
    return colorHex(token.$value);
  }
  const css = transformCSSValue(
    { ...token, partialAliasOf: undefined },
    { tokensSet: tokens, color: { legacyHex: true } },
  );
  if (token.$type === "typography") {
    return Object.fromEntries(
      Object.entries(css).map(([key, value]) => [
        key.replace(/-([a-z])/g, (_, c) => c.toUpperCase()),
        value,
      ]),
    );
  }
  return ["border", "gradient", "shadow"].includes(token.$type)
    ? expandHex(css["."] ?? css)
    : css;
}

async function valuesCommand(resolverPath, [jsonPath, mjsPath], options) {
  const { resolution, parsed, resolved } = await load(resolverPath);
  const resolver = parsed.resolver;
  // Terrazzo sorts the tokens by id. The files' own order carries meaning,
  // such as light before bold, so the exports keep it.
  const written = [...resolution.tokens(resolved[0].input).keys()];
  const mode = resolution.order.find(
    (entry) =>
      entry.type === "modifier" && entry.name === options.mode_modifier,
  );
  const values = {};
  for (const context of ["light", "dark"]) {
    const input = mode ? { [mode.name]: context } : {};
    if (!resolver.isValidInput(input)) {
      fail([
        `${resolution.rel}: no valid token values for ${context}; check the modifier contexts and defaults`,
      ]);
    }
    const tokens = resolver.apply(input);
    values[context] = Object.fromEntries(
      [...new Set([...written, ...Object.keys(tokens)])].map((id) => [
        id,
        valueCSS(tokens[id], tokens),
      ]),
    );
  }
  const json = JSON.stringify(values, null, 2);
  writeOutput(jsonPath, `${json}\n`);
  writeOutput(mjsPath, `export const { light, dark } = ${json};\n`);
}

async function bundleCommand(resolverPath, [outPath]) {
  const { resolution, parsed } = await load(resolverPath);
  const { sets, modifiers, resolutionOrder } = parsed.resolver.source;
  const bundled = resolution.doc;
  for (const [name, set] of Object.entries(bundled.sets ?? {})) {
    set.sources = sets[name].sources;
  }
  for (const [name, modifier] of Object.entries(bundled.modifiers ?? {})) {
    modifier.contexts = modifiers[name].contexts;
  }
  bundled.resolutionOrder = bundled.resolutionOrder.map((entry, i) =>
    /^#\/(sets|modifiers)\//.test(entry.$ref) ? entry : resolutionOrder[i],
  );
  writeOutput(outPath, `${JSON.stringify(bundled, null, 2)}\n`);
}

// A translucent foreground as it shows over an opaque background: each
// sRGB channel mixed by the foreground's alpha, as a browser composites.
function composite(foreground, background) {
  const fg = toColor(foreground).to("srgb").toGamut();
  const bg = toColor(background).to("srgb").toGamut();
  const a = fg.alpha;
  return {
    colorSpace: "srgb",
    components: fg.coords.map((c, i) => a * c + (1 - a) * bg.coords[i]),
    alpha: 1,
  };
}

// The ids that a rule's patterns name: those that match a pattern without a
// leading "!" and no pattern with one. "*" matches any characters, dots
// included. A pattern that matches no id is a problem, as is one whose every
// match is excluded, so a renamed token can't drop out of a rule unseen.
function select(patterns, ids, where, problems, kind = "token") {
  const globs = [patterns].flat().map((pattern) => {
    const excludes = pattern.startsWith("!");
    const source = (excludes ? pattern.slice(1) : pattern)
      .split("*")
      .map((part) => part.replace(/[\\^$.*+?()[\]{}|]/g, "\\$&"))
      .join(".*");
    return { pattern, excludes, regexp: new RegExp(`^${source}$`) };
  });
  const excluded = (id) => globs.some((g) => g.excludes && g.regexp.test(id));
  const selected = new Set();
  for (const { pattern, excludes, regexp } of globs) {
    const matches = ids.filter(
      (id) => regexp.test(id) && (excludes || !excluded(id)),
    );
    if (matches.length === 0) {
      problems.push(`${where}: ${pattern} matches no ${kind}`);
    }
    if (!excludes) {
      for (const id of matches) {
        selected.add(id);
      }
    }
  }
  return selected;
}

// The WCAG 2 minimum ratios, for text and for large text.
const MINIMUM_CONTRAST = {
  AA: { text: 4.5, large: 3 },
  AAA: { text: 7, large: 4.5 },
};

// One contrast pair in one permutation: the problem, or null when the pair
// passes. WCAG 2's ratio is for opaque colors, so a translucent foreground
// is first composited over the background. A translucent background is
// refused: what shows through it isn't known.
function contrastProblem(pair, level, input, tokens) {
  const where = `contrast pair ${pair.foreground} on ${pair.background}`;
  for (const id of [pair.foreground, pair.background]) {
    if (tokens[id]?.$type !== "color") {
      return `${where}: ${id} isn't a color token`;
    }
  }
  const bgAlpha = tokens[pair.background].$value.alpha ?? 1;
  if (bgAlpha < 1) {
    return `${where}: ${pair.background} has alpha ${bgAlpha}, and a translucent background's contrast depends on what lies behind it; pair the foreground with an opaque background (when ${label(input)})`;
  }
  let foreground = tokens[pair.foreground].$value;
  const fgAlpha = foreground.alpha ?? 1;
  let over = "";
  if (fgAlpha < 1) {
    foreground = composite(foreground, tokens[pair.background].$value);
    over = ` (${pair.foreground} at alpha ${fgAlpha}, composited over ${pair.background})`;
  }
  const minimum = MINIMUM_CONTRAST[level][pair.large_text ? "large" : "text"];
  const ratio = toColor(foreground).contrast(
    toColor(tokens[pair.background].$value),
    "WCAG21",
  );
  if (ratio >= minimum) {
    return null;
  }
  const size = pair.large_text ? " for large text" : "";
  // Rounded down, so a ratio just below the minimum doesn't read as it.
  const shown = Math.floor(ratio * 100) / 100;
  return `${where} fails WCAG 2 ${level}${size}: expected ${minimum}, got ${shown} (${level})${over} (when ${label(input)})`;
}

// A token's resolved value as one string: equal strings are equal values. A
// color's hex only repeats its components, and its alpha is 1 when left out.
function valueKey({ $type, $value }) {
  return JSON.stringify([$type, $value], (_, value) => {
    if (value === null || typeof value !== "object" || Array.isArray(value)) {
      return value;
    }
    const plain =
      "colorSpace" in value
        ? { ...value, alpha: value.alpha ?? 1, hex: undefined }
        : value;
    return Object.fromEntries(
      Object.entries(plain).sort(([a], [b]) => a.localeCompare(b)),
    );
  });
}

// alias_rules, in every permutation: each token a rule names is an alias as
// a whole, as written in the file that wins there; its direct target is one
// the rule allows; and its value is that of no forbidden token. Patterns
// that match nothing go to `unmatched`.
function aliasProblems(rules, resolution, resolved, ids, unmatched) {
  const problems = new Problems();
  const written = resolved.map(({ input }) => resolution.tokens(input));
  for (const [i, rule] of rules.entries()) {
    const where = `alias_rules[${i}]`;
    const named = select(rule.tokens, ids, where, unmatched);
    const targets = select(rule.targets, ids, where, unmatched);
    const forbidden = rule.not_values_of
      ? [...select(rule.not_values_of, ids, where, unmatched)]
      : [];
    for (const [p, { input, tokens }] of resolved.entries()) {
      const values = new Map(forbidden.map((id) => [valueKey(tokens[id]), id]));
      for (const id of named) {
        // A token the files don't write with a $value counts as no alias.
        const source = written[p].get(id);
        const file = source?.file ?? resolution.rel;
        const target = aliasOf(source?.value);
        if (target === undefined) {
          problems.add(
            file,
            `${id} isn't an alias, which ${where} requires`,
            input,
          );
        } else if (!targets.has(target)) {
          problems.add(
            file,
            `${id} aliases ${target}, which ${where} doesn't allow`,
            input,
          );
        }
        const same = values.get(valueKey(tokens[id]));
        if (same !== undefined) {
          problems.add(
            file,
            `${id} has the value of ${same}, which ${where} doesn't allow`,
            input,
          );
        }
      }
    }
  }
  return problems.list(resolved.length);
}

// Whether any part of a value is written out and not an alias. An empty list
// or object is written out too.
function hasRaw(value) {
  if (value === null || typeof value !== "object") {
    return aliasOf(value) === undefined;
  }
  const parts = Object.values(value);
  return parts.length === 0 || parts.some(hasRaw);
}

// raw_values: each token with a raw value in a file it doesn't name. This
// reads the files as written, because a value that every permutation
// overrides is in no resolved set. An inline group has no file to name.
function rawProblems(patterns, resolution, unmatched) {
  const names = new Map(
    [...resolution.files.keys()].map((file) => [
      relative(dirname(resolution.rel), file).replaceAll(sep, "/"),
      file,
    ]),
  );
  const allowed = select(
    patterns,
    [...names.keys()],
    "raw_values",
    unmatched,
    "file",
  );
  const sources = [...names]
    .filter(([name]) => !allowed.has(name))
    .map(([, file]) => [file, resolution.files.get(file)]);
  for (const { where, tokens } of resolution.inline) {
    sources.push([`${resolution.rel} (${where})`, tokens]);
  }
  const problems = [];
  for (const [file, tokens] of sources) {
    walk(tokens, [], undefined, (id, { $value }) => {
      if (hasRaw($value)) {
        problems.push(
          `${file}: ${id} has a raw value, which raw_values allows only in ${[patterns].flat().join(", ")}`,
        );
      }
    });
  }
  return problems;
}

// Two-space JSON with each array of numbers on one line, or on a line of its
// own when that passes 80 columns, as Biome and Prettier lay out the palette
// files' components, so a formatter run over the committed files leaves them
// as generated.
function formatJson(value) {
  return JSON.stringify(value, null, 2).replace(
    /^( *)(.*)\[\s+([-\d.e,\s]+?)\s+\](,?)$/gm,
    (_, indent, key, list, comma) => {
      const items = list.split(/,\s+/).join(", ");
      const line = `${indent}${key}[${items}]${comma}`;
      return line.length <= 80
        ? line
        : `${indent}${key}[\n${indent}  ${items}\n${indent}]${comma}`;
    },
  );
}

// tokens_test.
async function check(resolverPath, options) {
  const { resolution, resolved } = await load(resolverPath);
  const level = options.contrast_level ?? "AA";
  // The structure check has shown that every permutation has the same ids.
  const ids = Object.keys(resolved[0].tokens);
  const unmatched = [];
  const pairs = (options.contrast ?? []).flatMap((entry, i) => {
    const where = `contrast[${i}]`;
    const foregrounds = select(entry.foreground, ids, where, unmatched);
    const backgrounds = [...select(entry.background, ids, where, unmatched)];
    return [...foregrounds].flatMap((foreground) =>
      backgrounds.map((background) => ({
        foreground,
        background,
        large_text: entry.large_text,
      })),
    );
  });
  const aliases = aliasProblems(
    options.alias_rules ?? [],
    resolution,
    resolved,
    ids,
    unmatched,
  );
  const raw = options.raw_values?.length
    ? rawProblems(options.raw_values, resolution, unmatched)
    : [];
  const paired = new Set(pairs.map((pair) => pair.foreground));
  const unpaired = options.contrast_covers?.length
    ? [...select(options.contrast_covers, ids, "contrast_covers", unmatched)]
        .filter((id) => resolved[0].tokens[id].$type === "color")
        .filter((id) => !paired.has(id))
    : [];
  const contrast = resolved.flatMap(({ input, tokens }) =>
    pairs
      .map((pair) => contrastProblem(pair, level, input, tokens))
      .filter((problem) => problem !== null),
  );
  const problems = [
    ...unmatched.map((p) => `${resolution.rel}: ${p}`),
    ...raw,
    ...aliases,
    ...unpaired.map(
      (id) =>
        `${resolution.rel}: ${id} matches contrast_covers, but isn't the foreground of any contrast entry`,
    ),
    ...contrast.map((p) => `${resolution.rel}: ${p}`),
  ];
  if (problems.length > 0) {
    fail(problems);
  }
  console.log(
    `tokens check: ${ids.length} tokens, ${resolved.length} permutations, ${resolution.files.size} files, ${pairs.length} contrast pairs`,
  );
}

// What a token contributes to CSS in one permutation: the token it aliases
// directly (its var()), the tokens its parts alias, and its resolved value.
// Two permutations that agree on this need no second declaration.
function signature(token) {
  return JSON.stringify([
    token.aliasChain?.[0] ?? null,
    token.partialAliasOf ?? null,
    token.$value,
  ]);
}

// The ids whose signature changes when only `name` changes: compared
// between every two permutations that differ in that modifier alone.
function varying(resolved, name, refs) {
  const ids = new Set();
  for (const a of resolved) {
    for (const b of resolved) {
      const others = Object.keys(a.input).filter((n) => n !== name);
      if (
        a.input[name] === b.input[name] ||
        others.some((n) => a.input[n] !== b.input[n])
      ) {
        continue;
      }
      for (const [id, token] of Object.entries(a.tokens)) {
        if (signature(token) !== signature(b.tokens[id])) {
          ids.add(id);
        }
      }
    }
  }
  // A string's var() computes in the scope where the string is declared,
  // and aliases inherit that computed value. Redeclare both at each switch.
  let size = -1;
  while (size !== ids.size) {
    size = ids.size;
    for (const [id, targets] of refs) {
      if (targets.some((target) => ids.has(target))) {
        ids.add(id);
      }
    }
  }
  return ids;
}

function cssReferences(resolution, resolved, prefix) {
  const refs = new Map();
  const problems = new Problems();
  for (const { input, tokens } of resolved) {
    const originals = resolution.tokens(input);
    const properties = new Map(
      Object.keys(tokens).map((id) => [makeCSSVar(id, { prefix }), id]),
    );
    for (const [id, token] of Object.entries(tokens)) {
      const targets = refs.get(id) ?? [];
      if (token.aliasChain?.length) {
        targets.push(...token.aliasChain);
      } else if (token.$type === "string") {
        for (const [, property] of token.$value.matchAll(
          /\bvar\(\s*(--[\w\p{L}-]+)\s*[,)]/giu,
        )) {
          if (properties.has(property)) {
            targets.push(properties.get(property));
          } else if (
            prefix &&
            property.startsWith(`--${prefix.toLowerCase()}-`)
          ) {
            problems.add(
              originals.get(id)?.file ?? resolution.rel,
              `${id} refers to ${property}, which no token defines`,
              input,
            );
          }
        }
      }
      if (targets.length) {
        refs.set(id, targets);
      }
    }
  }
  if (problems.size) {
    fail(problems.list(resolved.length));
  }
  return refs;
}

const scaleOf = (id) => id.slice(0, id.lastIndexOf("."));

// The palette scales tokens_css keeps: those a token outside `palette`
// refers to, then those a token in a kept scale refers to, until no more
// are added, in any permutation. A token's aliasChain holds its whole chain
// of aliases, but partialAliasOf, for the parts of a composite value, only
// the tokens they name, so their own aliases come from the next round.
// Every var() a kept token writes then names a kept token.
function keptScales(resolved, palette, cssRefs) {
  const scales = new Set();
  const refs = (token) => {
    const ids = [...(cssRefs.get(token.id) ?? [])];
    const add = (value) => {
      if (typeof value === "string") {
        ids.push(value);
      } else if (value !== null && typeof value === "object") {
        for (const child of Object.values(value)) {
          add(child);
        }
      }
    };
    add(token.partialAliasOf ?? {});
    return ids.filter((id) => inGroup(id, palette)).map(scaleOf);
  };
  const keeps = (id) => !inGroup(id, palette) || scales.has(scaleOf(id));
  let size = -1;
  while (scales.size !== size) {
    size = scales.size;
    for (const { tokens } of resolved) {
      for (const [id, token] of Object.entries(tokens)) {
        if (keeps(id)) {
          for (const scale of refs(token)) {
            scales.add(scale);
          }
        }
      }
    }
  }
  return scales;
}

function inGroup(id, group) {
  return group !== "" && (id === group || id.startsWith(`${group}.`));
}

const SAFE_NAME = /^[A-Za-z0-9_-]+$/;

// tokens_css: the blocks, in cascade order, each with the permutation it
// declares and the ids it declares.
//
//   :root                                       defaults, every token
//   [data-<theme>="T"]                          each theme, its theme tokens
//   @media dark :root:not([data-<mode>="light"])        default theme, dark
//   @media dark [data-<theme>="T"]:not([data-<mode>="light"])   T, dark
//   [data-<mode>="light"], [data-<mode>="dark"]         default theme
//   [data-<theme>="T"][data-<mode>="light" | "dark"]    T
//
// Selectors of equal specificity follow source order, so a later block
// wins: a theme over the defaults, a theme's dark over the default dark,
// and an explicit mode on the element over the media query, which its
// :not() also turns off.
function cssBlocks(resolution, resolved, options) {
  const problems = [];
  const modifiers = resolution.order.filter((e) => e.type === "modifier");
  const byName = new Map(modifiers.map((m) => [m.name, m]));
  const themeName = options.theme_modifier;
  const modeName = options.mode_modifier;
  const { light, dark } = options;
  for (const m of modifiers) {
    if (m.name !== themeName && m.name !== modeName) {
      problems.push(
        `modifier ${m.name} is neither the theme modifier (${themeName}) nor the mode modifier (${modeName}); tokens_css builds only those two`,
      );
    }
    if (typeof m.default !== "string") {
      problems.push(
        `modifier ${m.name} has no default context, which :root needs`,
      );
    }
    for (const context of Object.keys(m.contexts)) {
      if (!SAFE_NAME.test(context)) {
        problems.push(
          `modifier ${m.name}: context ${JSON.stringify(context)} can't be an attribute value; use letters, digits, - and _`,
        );
      }
    }
  }
  const mode = byName.get(modeName);
  if (mode) {
    const contexts = Object.keys(mode.contexts).sort();
    if (contexts.join() !== [dark, light].sort().join()) {
      problems.push(
        `modifier ${modeName} has contexts ${contexts.join(", ")}; tokens_css needs exactly ${light} and ${dark}`,
      );
    } else if (mode.default !== light) {
      problems.push(
        `modifier ${modeName}'s default is ${mode.default}; tokens_css needs ${light}`,
      );
    }
  }
  if (problems.length > 0) {
    fail(problems.map((p) => `${resolution.rel}: ${p}`));
  }

  const theme = byName.get(themeName);
  const themes = theme ? Object.keys(theme.contexts) : [];
  const defaults = Object.fromEntries(
    modifiers.map((m) => [m.name, m.default]),
  );
  const ids = Object.keys(resolved[0].tokens).sort();
  const refs = cssReferences(resolution, resolved, options.prefix);
  const usedScales = keptScales(resolved, options.palette, refs);
  const keep = ids.filter(
    (id) => !inGroup(id, options.palette) || usedScales.has(scaleOf(id)),
  );
  const only = (set) => keep.filter((id) => set.has(id));
  const themeIds = theme ? only(varying(resolved, themeName, refs)) : [];
  const modeIds = mode ? only(varying(resolved, modeName, refs)) : [];

  const t = `data-${themeName}`;
  const m = `data-${modeName}`;
  const notLight = `:not([${m}="${light}"])`;
  const media = "@media (prefers-color-scheme: dark)";
  const blocks = [{ selector: ":root", input: defaults, ids: keep }];
  for (const name of themeIds.length ? themes : []) {
    blocks.push({
      selector: `[${t}="${name}"]`,
      input: { ...defaults, [themeName]: name },
      ids: themeIds,
    });
  }
  if (mode) {
    const darkInput = { ...defaults, [modeName]: dark };
    blocks.push({
      media,
      selector: `:root${notLight}`,
      input: darkInput,
      ids: modeIds,
    });
    for (const name of themes) {
      blocks.push({
        media,
        selector: `[${t}="${name}"]${notLight}`,
        input: { ...darkInput, [themeName]: name },
        ids: modeIds,
      });
    }
    for (const context of [light, dark]) {
      blocks.push({
        selector: `[${m}="${context}"]`,
        input: { ...defaults, [modeName]: context },
        ids: modeIds,
      });
    }
    for (const name of themes) {
      for (const context of [light, dark]) {
        blocks.push({
          selector: `[${t}="${name}"][${m}="${context}"]`,
          input: { ...defaults, [themeName]: name, [modeName]: context },
          ids: modeIds,
        });
      }
    }
  }
  return blocks.map((block) => ({
    ...block,
    scheme: mode && (block.input[modeName] === dark ? "dark" : "light"),
  }));
}

function prepareBlock(block, css) {
  const indent = block.media ? "    " : "  ";
  const declarations = [block.scheme && `color-scheme: ${block.scheme};`, css]
    .filter(Boolean)
    .join(`\n${indent}`);
  const rule = `${block.selector} {\n${indent}${declarations}\n${indent.slice(2)}}`;
  return block.media ? `${block.media} {\n  ${rule}\n}` : rule;
}

// tokens_css.
async function cssCommand(resolverPath, outPath, options) {
  const { resolution, parsed, resolved } = await load(resolverPath);
  const blocks = cssBlocks(resolution, resolved, options);
  for (const block of blocks) {
    for (const id of block.ids) {
      // plugin-css matches ids as globs.
      if (/[*?[\]{}!]/.test(id)) {
        fail([
          `${resolution.rel}: token id ${id} has a glob character, which tokens_css can't select`,
        ]);
      }
    }
  }
  const permutations = blocks
    .filter((block) => block.ids.length)
    .map((block) => ({
      input: block.input,
      include: block.ids,
      prepare: (css) => prepareBlock(block, css),
    }));
  const filename = "tokens.css";
  const config = defineConfig(
    {
      lint: { rules: {} },
      plugins: [
        cssPlugin({
          filename,
          permutations,
          legacyHex: true,
          transform(token, options) {
            if (
              token.aliasChain?.length ||
              !["border", "color", "gradient", "shadow"].includes(token.$type)
            ) {
              return undefined;
            }
            if (token.$type === "color" && token.$value.colorSpace === "srgb") {
              return colorHex(token.$value);
            }
            const css = transformCSSValue(token, options);
            if (typeof css === "string") {
              return expandHex(css);
            }
            const gamuts = Object.entries(css);
            return Object.fromEntries(
              gamuts.map(([gamut, value]) => [gamut, expandHex(value)]),
            );
          },
          variableName: (token) =>
            makeCSSVar(token.id, { prefix: options.prefix }),
        }),
      ],
    },
    { cwd: pathToFileURL(`${resolution.root}/`), logger: new StrictLogger() },
  );
  config.permutationLimit = Math.max(config.permutationLimit, resolved.length);
  let result;
  try {
    result = await build(parsed.tokens, {
      sources: parsed.sources,
      config,
      resolver: parsed.resolver,
      logger: new StrictLogger(),
    });
  } catch (error) {
    fail([`${resolution.rel}: ${error.message}`]);
  }
  const css = result.outputFiles.find((f) => f.filename === filename);
  // If no token varies with mode, the mode blocks only set color-scheme.
  const schemeOnly = blocks
    .filter((block) => block.scheme && !block.ids.length)
    .map((block) => `\n${prepareBlock(block, "")}\n`)
    .join("");
  writeOutput(outPath, css.contents + schemeOnly);
}

// Radix Colors' exports, as a plain object to look scales up in by name.
const radix = { ...radixColors };

// Radix Colors' solid scales: each export without a suffix that has a
// Dark, A and DarkA partner (`blue`, not `blueA` or `blueDark`).
function radixScales() {
  return Object.keys(radix)
    .filter((name) =>
      ["Dark", "A", "DarkA"].every((suffix) => `${name}${suffix}` in radix),
    )
    .sort();
}

// Radix's hex, #rrggbb or #rrggbbaa, as a DTCG sRGB color. DTCG's hex is six
// digits, so the alpha byte goes into `alpha`.
function radixColor(hex) {
  const [r, g, b, a = 255] = hex
    .match(/[0-9a-f]{2}/g)
    .map((byte) => Number.parseInt(byte, 16));
  return {
    colorSpace: "srgb",
    components: [r / 255, g / 255, b / 255],
    alpha: a / 255,
    hex: hex.slice(0, 7),
  };
}

// One scale in one mode, as a DTCG group palette.<scale> of the solid steps
// 1 to 12, which have no alpha, and the alpha steps a1 to a12: Radix's sRGB
// values, unrounded, so each gives back the exact byte.
function radixPalette(scale, mode, version) {
  const key = mode === "dark" ? `${scale}Dark` : scale;
  const group = {
    $type: "color",
    $description: `Radix Colors ${scale}, ${mode}, from @radix-ui/colors ${version}`,
  };
  for (let step = 1; step <= 12; step += 1) {
    const { alpha: _, ...$value } = radixColor(radix[key][`${scale}${step}`]);
    group[step] = { $value };
  }
  for (let step = 1; step <= 12; step += 1) {
    group[`a${step}`] = {
      $value: radixColor(radix[`${key}A`][`${scale}A${step}`]),
    };
  }
  return { palette: { [scale]: group } };
}

// REUSE's sidecar for each generated file: the values are Radix's.
const RADIX_LICENSE =
  "SPDX-FileCopyrightText: 2021 Radix\nSPDX-License-Identifier: MIT\n";

// radix_palettes.
function radixCommand(outDir, scales) {
  const known = radixScales();
  const unknown = scales.filter((s) => !known.includes(s));
  if (unknown.length > 0) {
    fail([
      `radix_palettes: ${unknown.join(", ")} isn't a Radix Colors scale; the scales are ${known.join(", ")}`,
    ]);
  }
  const { version } = JSON.parse(
    readFileSync(
      join(
        dirname(fileURLToPath(import.meta.resolve("@radix-ui/colors"))),
        "package.json",
      ),
      "utf8",
    ),
  );
  mkdirSync(outDir, { recursive: true });
  for (const scale of scales) {
    for (const mode of ["light", "dark"]) {
      const file = join(outDir, `${scale}.${mode}.tokens.json`);
      writeFileSync(
        file,
        `${formatJson(radixPalette(scale, mode, version))}\n`,
      );
      writeFileSync(`${file}.license`, RADIX_LICENSE);
    }
  }
}

main();

async function main() {
  const [command, ...args] = process.argv.slice(2);
  commandName = `tokens ${command}`;
  switch (command) {
    case "check":
      await check(args[0], JSON.parse(args[1] ?? "{}"));
      break;
    case "css":
    case "values":
    case "bundle": {
      const [tree, resolver, ...rest] = args;
      const options = JSON.parse(rest.pop());
      // Run in the tree of srcs, with outputs relative to the caller.
      const outputs = rest.map((path) => resolve(path));
      process.chdir(tree);
      if (command === "css") {
        await cssCommand(resolver, outputs[0], {
          theme_modifier: "theme",
          mode_modifier: "mode",
          light: "light",
          dark: "dark",
          palette: "palette",
          ...options,
        });
      } else if (command === "values") {
        await valuesCommand(resolver, outputs, options);
      } else {
        await bundleCommand(resolver, outputs);
      }
      break;
    }
    case "radix":
      radixCommand(args[0], args.slice(1));
      break;
    case "scales":
      console.log(radixScales().join("\n"));
      break;
    default:
      console.error(`launch.mjs: unknown command ${command}`);
      process.exitCode = 2;
  }
}
