// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package handover

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/netip"
)

// Ready is the line that the proxy writes on its standard output once it's shut in. The supervisor gives it the
// workload's [Values] only then.
const Ready = "ready\n"

// The errors have no part of the document, which holds secrets.
var (
	errDocument   = errors.New("the handover isn't a valid document")
	errIncomplete = errors.New("the handover lacks a value")
)

// Credential is one entry of the workload's credentials, with its value.
type Credential struct {
	Name  string
	Kind  string
	Token Token
}

// Document is what the proxy needs to shut itself in, and for one boot of one workload. The values of the workload's
// credentials aren't in it: they come later, as [Values].
type Document struct {
	WorkloadID string
	// LLMProfile is the model profile as PROVIDER:NAME, or empty without one.
	LLMProfile string
	// ServerSocket is the path of the server's socket, which takes model requests.
	ServerSocket string

	// What the host shows on this boot's link to the guest.
	HostCertificate []byte // DER
	HostKey         Key

	// AllowPrivate lists private IPv4 targets that the workload may connect to.
	AllowPrivate []netip.AddrPort
	// NameServers are the host's, which the proxy asks. It can't look for them itself.
	NameServers []netip.AddrPort

	// The proxy can't ask its system for these once it's shut in, so the supervisor reads them at the boot.
	// SandboxNameServers are the addresses that the host's resolver asks.
	//exhaustruct:optional
	SandboxNameServers []netip.Addr
	// Networks are those of the host's interfaces, each with the host's own address in it. The workload reaches
	// none of them.
	Networks []netip.Prefix

	// Inherited says where the proxy's connections are, where their descriptors don't: on Windows. Only the
	// package proxyinherit reads it, and it's no secret.
	Inherited []byte
}

// Values are what the proxy gets once it's shut in.
type Values struct {
	Credentials []Credential
}

// wire is a Document as JSON, with its secrets as they are.
type wire struct {
	WorkloadID         string           `json:"workloadId"`
	LLMProfile         string           `json:"llmProfile,omitzero"`
	ServerSocket       string           `json:"serverSocket"`
	HostCertificate    []byte           `json:"hostCertificate"`
	HostKey            []byte           `json:"hostKey"`
	AllowPrivate       []netip.AddrPort `json:"allowPrivate,omitempty"`
	NameServers        []netip.AddrPort `json:"nameServers,omitempty"`
	SandboxNameServers []netip.Addr     `json:"sandboxNameServers,omitempty"`
	Networks           []netip.Prefix   `json:"networks"`
	Inherited          []byte           `json:"inherited,omitempty"`
}

type wireValues struct {
	Credentials []wireCredential `json:"credentials"`
}

type wireCredential struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Token string `json:"token"`
}

// Encode writes the document, secrets included, to the proxy's standard input.
func (d Document) Encode(writer io.Writer) error {
	out := wire{
		WorkloadID:         d.WorkloadID,
		LLMProfile:         d.LLMProfile,
		ServerSocket:       d.ServerSocket,
		HostCertificate:    d.HostCertificate,
		HostKey:            d.HostKey.Reveal(),
		AllowPrivate:       d.AllowPrivate,
		NameServers:        d.NameServers,
		SandboxNameServers: d.SandboxNameServers,
		Networks:           d.Networks,
		Inherited:          d.Inherited,
	}

	return encode(writer, out)
}

// Encode writes the values to the proxy's standard input, after its document.
func (v Values) Encode(writer io.Writer) error {
	out := wireValues{Credentials: []wireCredential{}}
	for _, credential := range v.Credentials {
		out.Credentials = append(out.Credentials,
			wireCredential{
				Name:  credential.Name,
				Kind:  credential.Kind,
				Token: credential.Token.Reveal(),
			})
	}

	return encode(writer, out)
}

func encode(writer io.Writer, out any) error {
	err := json.MarshalWrite(writer, out)
	if err != nil {
		return fmt.Errorf("write the handover: %w", err)
	}

	return nil
}

// Reader reads what the supervisor writes to the proxy's standard input: a [Document], and then [Values].
type Reader struct {
	decoder *jsontext.Decoder
}

// NewReader reads from the start of from.
func NewReader(from io.Reader) Reader {
	return Reader{decoder: jsontext.NewDecoder(from)}
}

// Document reads the document, and checks that it has each value that the proxy needs. It doesn't wait for what
// comes after it.
func (r Reader) Document() (Document, error) {
	var got wire

	err := r.next(&got)
	if err != nil {
		return Document{}, err
	}

	if !got.complete() {
		return Document{}, fmt.Errorf(
			"%w: the workload, the server's socket, a key or the host's networks",
			errIncomplete,
		)
	}

	return Document{
		WorkloadID:         got.WorkloadID,
		LLMProfile:         got.LLMProfile,
		ServerSocket:       got.ServerSocket,
		HostCertificate:    got.HostCertificate,
		HostKey:            NewKey(got.HostKey),
		AllowPrivate:       got.AllowPrivate,
		NameServers:        got.NameServers,
		SandboxNameServers: got.SandboxNameServers,
		Networks:           got.Networks,
		Inherited:          got.Inherited,
	}, nil
}

// Values reads the values that follow the document, and checks each credential.
func (r Reader) Values() (Values, error) {
	var got wireValues

	err := r.next(&got)
	if err != nil {
		return Values{}, err
	}

	var made Values

	for _, credential := range got.Credentials {
		if credential.Name == "" || credential.Kind == "" || credential.Token == "" {
			return Values{}, fmt.Errorf("%w: a credential's name, kind or token", errIncomplete)
		}

		made.Credentials = append(made.Credentials,
			Credential{
				Name:  credential.Name,
				Kind:  credential.Kind,
				Token: NewToken(credential.Token),
			})
	}

	return made, nil
}

func (r Reader) next(into any) error {
	err := json.UnmarshalDecode(r.decoder, into, json.RejectUnknownMembers(true))
	if err != nil {
		return errDocument // The decoder's own error can quote a secret.
	}

	return nil
}

func (w wire) complete() bool {
	return w.WorkloadID != "" && w.ServerSocket != "" &&
		len(w.HostCertificate) != 0 && len(w.HostKey) != 0 && len(w.Networks) != 0
}
