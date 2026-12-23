{{- define "nosquare.name" -}}
{{- if contains .Chart.Name .Release.Name }}{{ .Release.Name | trunc 52 | trimSuffix "-" }}{{ else }}{{ printf "%s-%s" .Release.Name .Chart.Name | trunc 52 | trimSuffix "-" }}{{ end }}
{{- end }}

{{- define "nosquare.selector" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "nosquare.labels" -}}
{{ include "nosquare.selector" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end }}

{{- define "nosquare.image" -}}
{{ .Values.image.repository }}{{ if .Values.image.digest }}@{{ .Values.image.digest }}{{ else }}:{{ .Values.image.tag | default .Chart.AppVersion }}{{ end }}
{{- end }}

{{- define "nosquare.host" -}}
{{ (urlParse (required "baseURL is required, e.g. https://nosquare.example.org" .Values.baseURL)).hostname }}
{{- end }}

{{- define "nosquare.podSecurity" -}}
automountServiceAccountToken: false
enableServiceLinks: false
securityContext:
  runAsNonRoot: true
  runAsUser: 65532
  runAsGroup: 65532
  seccompProfile: {type: RuntimeDefault}
{{- with .Values.imagePullSecrets }}
imagePullSecrets: {{ toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{- define "nosquare.containerSecurity" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities: {drop: [ALL]}
{{- end }}

{{/* What nobody should overlook before the address is public. Both can be answered with a deliberate value. */}}
{{- define "nosquare.checkExposure" -}}
{{- if or .Values.ingress.enabled .Values.httpRoute.enabled }}
{{- if not (hasKey .Values.settings "NOSQUARE_TRUSTED_PROXIES") }}
{{- fail "settings.NOSQUARE_TRUSTED_PROXIES is missing: name the networks your ingress controller connects from, or all visitors share one limit and one of them can block sign-in for everybody. \"\" if there is no proxy that sets X-Forwarded-For" }}
{{- end }}
{{- if and .Values.networkPolicy.enabled (not .Values.networkPolicy.ingressFrom) }}
{{- fail "networkPolicy.ingressFrom is missing: name the namespace or pods of your ingress controller, or every pod of the cluster can go around it. [{namespaceSelector: {}}] if that is what you want" }}
{{- end }}
{{- end }}
{{- end }}
