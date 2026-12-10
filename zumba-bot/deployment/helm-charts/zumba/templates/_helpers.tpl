{{/*
Expand the name of the chart.
*/}}
{{- define "zumba.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "zumba.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "zumba.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "zumba.labels" -}}
helm.sh/chart: {{ include "zumba.chart" . }}
{{ include "zumba.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "zumba.selectorLabels" -}}
app.kubernetes.io/name: {{ include "zumba.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
n8n specific labels
*/}}
{{- define "zumba.n8n.labels" -}}
{{ include "zumba.labels" . }}
app.kubernetes.io/component: n8n
{{- end }}

{{/*
n8n selector labels
*/}}
{{- define "zumba.n8n.selectorLabels" -}}
{{ include "zumba.selectorLabels" . }}
app.kubernetes.io/component: n8n
{{- end }}

{{/*
postgres specific labels
*/}}
{{- define "zumba.postgres.labels" -}}
{{ include "zumba.labels" . }}
app.kubernetes.io/component: postgres
{{- end }}

{{/*
postgres selector labels
*/}}
{{- define "zumba.postgres.selectorLabels" -}}
{{ include "zumba.selectorLabels" . }}
app.kubernetes.io/component: postgres
{{- end }}

{{/*
evolution-api specific labels
*/}}
{{- define "zumba.evolutionApi.labels" -}}
{{ include "zumba.labels" . }}
app.kubernetes.io/component: evolution-api
{{- end }}

{{/*
evolution-api selector labels
*/}}
{{- define "zumba.evolutionApi.selectorLabels" -}}
{{ include "zumba.selectorLabels" . }}
app.kubernetes.io/component: evolution-api
{{- end }}

{{/*
whatsapp-bot specific labels
*/}}
{{- define "zumba.whatsappBot.labels" -}}
{{ include "zumba.labels" . }}
app.kubernetes.io/component: whatsapp-bot
{{- end }}

{{/*
whatsapp-bot selector labels
*/}}
{{- define "zumba.whatsappBot.selectorLabels" -}}
{{ include "zumba.selectorLabels" . }}
app.kubernetes.io/component: whatsapp-bot
{{- end }}

{{/*
Labels for the pods of the whatsapp-bot CronJobs. Deliberately NOT the
selectorLabels: those select the bot's Service, and a running busybox trigger
pod (no readiness probe, so Ready at once) would become a Service endpoint
itself; its own wget then lands on itself about half of the time
("Connection refused"), see 2026-12-10.
*/}}
{{- define "zumba.whatsappBot.jobLabels" -}}
{{ include "zumba.selectorLabels" . }}
app.kubernetes.io/component: whatsapp-bot-job
{{- end }}

{{/*
admin-ui specific labels
*/}}
{{- define "zumba.adminUi.labels" -}}
{{ include "zumba.labels" . }}
app.kubernetes.io/component: admin-ui
{{- end }}

{{/*
admin-ui selector labels
*/}}
{{- define "zumba.adminUi.selectorLabels" -}}
{{ include "zumba.selectorLabels" . }}
app.kubernetes.io/component: admin-ui
{{- end }}

{{/*
classifier specific labels
*/}}
{{- define "zumba.classifier.labels" -}}
{{ include "zumba.labels" . }}
app.kubernetes.io/component: classifier
{{- end }}

{{/*
classifier selector labels
*/}}
{{- define "zumba.classifier.selectorLabels" -}}
{{ include "zumba.selectorLabels" . }}
app.kubernetes.io/component: classifier
{{- end }}

{{/*
renderer specific labels
*/}}
{{- define "zumba.renderer.labels" -}}
{{ include "zumba.labels" . }}
app.kubernetes.io/component: renderer
{{- end }}

{{/*
renderer selector labels
*/}}
{{- define "zumba.renderer.selectorLabels" -}}
{{ include "zumba.selectorLabels" . }}
app.kubernetes.io/component: renderer
{{- end }}

{{/*
wrapped specific labels
*/}}
{{- define "zumba.wrapped.labels" -}}
{{ include "zumba.labels" . }}
app.kubernetes.io/component: wrapped
{{- end }}

{{/*
wrapped selector labels
*/}}
{{- define "zumba.wrapped.selectorLabels" -}}
{{ include "zumba.selectorLabels" . }}
app.kubernetes.io/component: wrapped
{{- end }}

{{/*
ngrok specific labels
*/}}
{{- define "zumba.ngrok.labels" -}}
{{ include "zumba.labels" . }}
app.kubernetes.io/component: ngrok
{{- end }}

{{/*
ngrok selector labels
*/}}
{{- define "zumba.ngrok.selectorLabels" -}}
{{ include "zumba.selectorLabels" . }}
app.kubernetes.io/component: ngrok
{{- end }}
