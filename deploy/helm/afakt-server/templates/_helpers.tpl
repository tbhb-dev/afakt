{{/*
SPDX-License-Identifier: Apache-2.0
Copyright Tony Burns
*/}}

{{- define "afakt-server.selector" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name | quote }}
{{- end -}}

{{- define "afakt-server.metadata" -}}
name: {{ .Release.Name | quote }}
labels:
  {{- include "afakt-server.selector" . | nindent 2 }}
  app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}
