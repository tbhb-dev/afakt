// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kbmarkdown reads YAML frontmatter and CommonMark with GFM and footnotes.
// MDX is treated as Markdown; JSX attributes and JavaScript imports are not links.
package kbmarkdown

import (
 "bytes"
 "fmt"
 "strings"

 "go.tbhb.dev/afakt/internal/domain/kb"
 "go.yaml.in/yaml/v3"
)

func Parse(path string, src []byte) *kb.Page {
 p := &kb.Page{Path:path, Source:src, Data:make(map[string]any), Fields:make(map[string]kb.Span)}
 first, rest, found := bytes.Cut(src, []byte("\n"))
 if !found || string(bytes.TrimSuffix(first, []byte("\r"))) != "---" {
  p.Unreadable = "The page must begin with a frontmatter delimiter."
  return p
 }
 start := len(first)+1
 for line := range bytes.SplitSeq(rest, []byte("\n")) {
  if string(bytes.TrimSuffix(line, []byte("\r"))) == "---" {
   if err := frontmatter(p, src[len(first)+1:start],len(first)+1); err != nil {
    p.Unreadable = fmt.Sprintf("The frontmatter is invalid: %s.",err)
    return p
   }
   readBody(p,min(start+len(line)+1,len(src)))
   return p
  }
  start += len(line)+1
 }
 p.Unreadable = "The frontmatter is missing its closing delimiter."
 return p
}

func frontmatter(p *kb.Page, src []byte, offset int) error {
 var doc yaml.Node
 if err := yaml.Unmarshal(src,&doc); err != nil { return fmt.Errorf("parse YAML: %w",err) }
 if len(doc.Content)==0 { return nil }
 if err := doc.Decode(&p.Data); err != nil { return fmt.Errorf("decode mapping: %w",err) }
 lines := []int{0}
 for i,b := range src { if b=='\n' { lines=append(lines,i+1) } }
 positions := locations{src:src, lines:lines, offset:offset, fields:p.Fields}
 positions.visit(doc.Content[0], "", false)
 return nil
}

type locations struct {
 src []byte
 lines []int
 offset int
 fields map[string]kb.Span
}

func (l locations) start(n *yaml.Node) int {
 start := l.lines[n.Line-1]
 for range n.Column-1 {
  start++
  for start<len(l.src) && l.src[start]&0xc0==0x80 { start++ }
 }
 return min(start,len(l.src))
}

func (l locations) visit(n *yaml.Node, key string, flow bool) int {
 start := l.start(n)
 end := start
 flow = flow || n.Style&yaml.FlowStyle!=0
 switch n.Kind {
 case yaml.MappingNode:
  for i:=0;i<len(n.Content);i+=2 {
   next := n.Content[i].Value
   if key!="" { next=key+"."+next }
   end=l.visit(n.Content[i+1],next,flow)
  }
 case yaml.SequenceNode:
  for i, child := range n.Content { end=l.visit(child,fmt.Sprintf("%s[%d]",key,i),flow) }
 default:
  end=l.scalarEnd(n,start,flow)
 }
 if n.Style&yaml.FlowStyle!=0 && (n.Kind==yaml.MappingNode || n.Kind==yaml.SequenceNode) {
  if end==start { end++ }
  if i:=bytes.IndexAny(l.src[min(end,len(l.src)):],"]}"); i>=0 { end+=i+1 }
 }
 if key!="" { l.fields[key]=kb.Span{Start:start+l.offset,End:end+l.offset} }
 return end
}

func (l locations) scalarEnd(n *yaml.Node,start int,flow bool) int {
 raw:=l.src[start:]
 if n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle)!=0 {
  for i:=1;i<len(raw);i++ {
   if raw[0]=='"' && raw[i]=='\\' { i++; continue }
   if raw[i]==raw[0] {
    if raw[0]=='\'' && i+1<len(raw) && raw[i+1]=='\'' { i++; continue }
    return start+i+1
   }
  }
 }
 if n.Kind==yaml.AliasNode { return min(start+len(n.Value)+1,len(l.src)) }
 // A plain scalar can contain spaces, commas outside flow collections, and literal hashes.
 end:=len(raw)
 if i:=bytes.IndexByte(raw,'\n');i>=0 { end=i }
 if flow { if i:=bytes.IndexAny(raw[:end],",]}");i>=0 { end=i } }
 if i:=strings.Index(string(raw[:end])," #");i>=0 { end=i }
 return start+len(bytes.TrimRight(raw[:end]," \t\r"))
}
