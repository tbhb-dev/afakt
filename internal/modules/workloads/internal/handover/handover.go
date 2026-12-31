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

// The descriptors that the proxy inherits on Linux and macOS.
const (
	GuestDescriptor   = 3
	ControlDescriptor = 4
)

// The errors have no part of the document, which holds secrets.
var (
	errDocument   = errors.New("the handover isn't a valid document")
	errIncomplete = errors.New("the handover lacks a value")
	errReady      = errors.New("the line isn't the proxy's ready line")
)

// Credential is one entry of the workload's credentials, with its value.
type Credential struct {
	Name  string
	Kind  string
	Token Token
}

// Document is what the proxy needs for one boot of one workload.
type Document struct {
	WorkloadID string
	// LLMProfile is the model profile as PROVIDER:NAME, or empty without one.
	LLMProfile string
	// ServerSocket is the path of the server's socket, which takes model requests.
	ServerSocket string

	// The keys of this boot's link to the guest.
	HostCertificate  []byte // DER
	HostKey          Key
	GuestCertificate []byte // DER. The one certificate that the host accepts.

	Credentials []Credential
	// AllowPrivate lists private IPv4 targets that the workload may connect to.
	AllowPrivate []netip.AddrPort
	// Inherited says where the proxy's two connections are, where their descriptors don't: on Windows. Only the
	// package proxyinherit reads it, and it's no secret.
	Inherited []byte
}

// wire is a Document as JSON, with its secrets as they are.
type wire struct {
	WorkloadID       string           `json:"workloadId"`
	LLMProfile       string           `json:"llmProfile,omitzero"`
	ServerSocket     string           `json:"serverSocket"`
	HostCertificate  []byte           `json:"hostCertificate"`
	HostKey          []byte           `json:"hostKey"`
	GuestCertificate []byte           `json:"guestCertificate"`
	Credentials      []wireCredential `json:"credentials,omitempty"`
	AllowPrivate     []netip.AddrPort `json:"allowPrivate,omitempty"`
	Inherited        []byte           `json:"inherited,omitempty"`
}

type wireCredential struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Token string `json:"token"`
}

// Encode writes the document, secrets included, to the proxy's standard input.
func (d Document) Encode(writer io.Writer) error {
	out := wire{
		WorkloadID:       d.WorkloadID,
		LLMProfile:       d.LLMProfile,
		ServerSocket:     d.ServerSocket,
		HostCertificate:  d.HostCertificate,
		HostKey:          d.HostKey.Reveal(),
		GuestCertificate: d.GuestCertificate,
		Credentials:      nil,
		AllowPrivate:     d.AllowPrivate,
		Inherited:        d.Inherited,
	}
	for _, credential := range d.Credentials {
		out.Credentials = append(out.Credentials,
			wireCredential{
				Name:  credential.Name,
				Kind:  credential.Kind,
				Token: credential.Token.Reveal(),
			})
	}

	err := json.MarshalWrite(writer, out)
	if err != nil {
		return fmt.Errorf("write the handover: %w", err)
	}

	return nil
}

// Decode reads the one document at the instance of from, and checks that it has each value that the proxy needs. It
// doesn't wait for the end of from.
func Decode(from io.Reader) (Document, error) {
	var got wire

	err := json.UnmarshalDecode(jsontext.NewDecoder(from), &got, json.RejectUnknownMembers(true))
	if err != nil {
		return Document{}, errDocument // The decoder's own error can quote a secret.
	}

	made := Document{
		WorkloadID:       got.WorkloadID,
		LLMProfile:       got.LLMProfile,
		ServerSocket:     got.ServerSocket,
		HostCertificate:  got.HostCertificate,
		HostKey:          NewKey(got.HostKey),
		GuestCertificate: got.GuestCertificate,
		Credentials:      nil,
		AllowPrivate:     got.AllowPrivate,
		Inherited:        got.Inherited,
	}
	for _, credential := range got.Credentials {
		if credential.Name == "" || credential.Kind == "" || credential.Token == "" {
			return Document{}, fmt.Errorf("%w: a credential's name, kind or token", errIncomplete)
		}

		made.Credentials = append(made.Credentials,
			Credential{
				Name:  credential.Name,
				Kind:  credential.Kind,
				Token: NewToken(credential.Token),
			})
	}

	if !got.complete() {
		return Document{}, fmt.Errorf(
			"%w: the workload, the server's socket or a key",
			errIncomplete,
		)
	}

	return made, nil
}

func (w wire) complete() bool {
	return w.WorkloadID != "" && w.ServerSocket != "" &&
		len(w.HostCertificate) != 0 && len(w.HostKey) != 0 && len(w.GuestCertificate) != 0
}

// Ready is the one line that the proxy writes on standard output when it's ready.
type Ready struct {
	// Certificate is the workload's certificate authority as PEM, which the guest has to trust.
	Certificate string `json:"certificate"`
}

// Encode writes the line.
func (r Ready) Encode(writer io.Writer) error {
	line, err := json.Marshal(r)
	if err == nil {
		_, err = writer.Write(append(line, '\n'))
	}

	if err != nil {
		return fmt.Errorf("say that the proxy is ready: %w", err)
	}

	return nil
}

// DecodeReady reads the proxy's line.
func DecodeReady(line []byte) (Ready, error) {
	var ready Ready

	err := json.Unmarshal(line, &ready, json.RejectUnknownMembers(true))
	if err != nil || ready.Certificate == "" {
		return Ready{}, errReady
	}

	return ready, nil
}
