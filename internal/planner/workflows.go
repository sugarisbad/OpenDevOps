package planner

import (
	"regexp"
	"strings"
)

// Destruction requires a cluster as the direct object. Neither "delete a
// Kubernetes pod" nor "delete a pod in the cluster" selects that dialog.
const (
	clusterPrefix    = `^(please |пожалуйста,? )?`
	clusterCreate    = clusterPrefix + `(provision|create|deploy|set up|spin up|launch|build|создай|создайте|разверни|разверните|подними|поднимите|установи) `
	clusterDestroy   = clusterPrefix + `(destroy|delete|remove|tear down|удали|удалите|уничтожь|снеси) `
	clusterModifiers = `((an?|the|my|our|new|managed|ha|yandex cloud|yandex|yc|мне|мой|наш|новый|управляемый|отказоустойчивый) )*`
	clusterPlatform  = `(kubernetes|k8s|k3s|кубернет[еи]с)`
	clusterObject    = `(` + clusterPlatform + `[ -])?(cluster|кластер)`
	infraCloud       = `(aws|amazon web services|eks|gcp|google cloud|gke|(microsoft )?azure|aks|ажур(е|а)?|selectel|селектел(а|е)?|vk|вк)`
	infraObject      = `(` + clusterObject + `( ` + clusterPlatform + `)?|infrastructure( from scratch)?|инфраструктуру( с нуля)?)`
)

// Workflow names select local dialogs, never command lines or check kinds.
// The same catalog drives offline matching, /do and both provider schemas.
var workflows = []struct {
	name   string
	intent *regexp.Regexp
}{
	{"observe", words(clusterPrefix + `((set up|configure) (cluster )?monitoring|(настрой|настройте) (мне )?мониторинг)`)},
	{"ops", words(clusterPrefix + `(plan (the )?cluster maintenance|(спланируй|спланируйте) обслуживание кластера)`)},
	{"verify-cluster", words(clusterPrefix + `((check|verify) (the )?(kubernetes )?cluster readiness|(проверь|проверьте) готовность кластера)`)},
	// Match cloud project requests before the broader Yandex Cloud dialog.
	{"infra", words(clusterCreate + clusterModifiers + `(cloud infrastructure|infrastructure in the cloud|облачную инфраструктуру|инфраструктуру в облаке|` +
		`(` + infraObject + `|` + clusterPlatform + `) (in|on|в|на) (облаке )?` + infraCloud + `|` +
		infraCloud + ` (cloud )?(managed )?` + infraObject + `)`)},
	{"provision", words(clusterCreate + clusterModifiers + `(` + clusterObject + `|` + clusterPlatform + `($| (in|on|в|на))|infrastructure from scratch|инфраструктуру с нуля)`)},
	{"destroy", words(clusterDestroy + clusterModifiers + clusterObject)},
	// Match setup before the broader read-only CI workflow.
	{"delivery", words(clusterPrefix + `(set up|configure|настрой|настройте) (мне )?ci/cd`)},
	{"rollout", words(clusterPrefix + `((update|change|replace) (the )?(deployment|application|app) image|` +
		`(обнови|обновите|измени|замени) образ (приложения|деплоймента|deployment))`)},
	{"incident", words(`incidents?|инцидент(а|ом|ы)?`)},
	{"team", words(`team|specialists?|командой|команду (специалистов|агентов)|специалист(ы|ов|ам|ами)`)},
	{"scale", words(`scale|rescale|replicas?|масштабируй|измени масштаб|реплик(а|и|у|ами)?`)},
	{"fix", words(`dockerfile|image digest|img001`)},
	{"checklist", words(`check[ -]?list|чек[ -]?лист(а)?`)},
	{"ci", words(`ci|github actions|ci/cd|пайплайн(а|ы)?|pipeline`)},
	{"diagnose", words(`log file|saved logs?|файл(а)? (с логами|логов|лога)|сохран[её]нны(й лог|е логи)`)},
	{"review", words(`staged|cached diff|saved (patch|diff)|patch file|base branch|индекс(е|а)?|подготовленные изменения|файл патча|сохран[её]нный (патч|дифф)`)},
	{"check-api", words(`check-api|model api|api access|check api|проверь api|api модели|доступ к api|подключение к модели`)},
	{"provider", words(`provider|switch models?|configure (a )?(local )?model|провайдер(а)?|смени модель|настрой (локальную )?модель`)},
	{"models", words(`models|модел(и|ей)`)},
	{"mcp", words(`mcp`)},
	{"settings", words(`setup|settings|cli configuration|настройк(и|у|ах)|конфигураци(ю|я) opendevops`)},
	{"delete-session", words(`delete (a |the |saved )?session|удали (сохран[её]нную )?сессию`)},
	{"prune-sessions", words(`prune|expired sessions|просроченные сессии|ист[её]кшие сессии`)},
	{"resume", words(`resume|продолжи (работу|сессию)|возобнови сессию|загрузи сессию`)},
	{"rerun", words(`rerun|repeat (the )?(last )?checks?|повтори (последнюю )?проверку|повтори проверки`)},
	{"save", words(`save (the |this |my )?(session|history)|сохрани (историю|сессию)`)},
	{"clear", words(`clear (the |my )?(chat|history)|очисти (историю|чат)`)},
	{"history", words(`chat history|investigation history|show history|историю (чата|проверок)|покажи историю`)},
	{"sessions", words(`sessions|сессий|сессии`)},
	{"show-session", words(`session|сессию`)},
	{"version", words(`cli version|opendevops version|version of opendevops|show version|версию (программы|cli|opendevops)|покажи версию`)},
	{"help", words(`help|справк(у|а)|помощь`)},
	// Prefer a more specific workflow such as "create an application checklist".
	{"platform", words(clusterPrefix + `(deploy|launch|create|разверни|разверните|запусти|подними|создай|создайте) ` +
		`((an?|the|my|our|new|мне|мо[её]|наше|новое) )*(` + clusterPlatform + ` )?(app|application|приложение)`)},
}

func Workflows() []string {
	names := make([]string, len(workflows))
	for i, w := range workflows {
		names[i] = w.name
	}
	return names
}

var workflowVerb = regexp.MustCompile(`^(please |пожалуйста,? )?(scale|rescale|increase|decrease|set|restore|run|start|launch|ask|investigate|check|review|inspect|diagnose|analyze|analyse|prepare|generate|create|make|fix|pin|publish|open|list|show|display|switch|change|configure|test|delete|prune|save|resume|repeat|rerun|clear|увеличь|уменьши|измени|установи|восстанови|масштабируй|запусти|начни|попроси|проверь|проверьте|посмотри|исследуй|разбери|проанализируй|подготовь|составь|создай|исправь|закрепи|опубликуй|открой|покажи|выведи|смени|настрой|удали|сохрани|возобнови|загрузи|продолжи|повтори|очисти)\s`)
var scaleVerb = words(`scale|rescale|increase|decrease|set|restore|change|масштабируй|увеличь|уменьши|измени|установи|восстанови`)
var fixVerb = words(`fix|pin|publish|исправь|закрепи|опубликуй`)
var clusterPart = words(`cluster[ -](roles?|role[ -]?bindings?|nodes?|pods?|services?|deployments?|namespaces?|credentials?|config)`)
var infraProvider = words(infraCloud)
var infraDestroy = words(clusterDestroy + clusterModifiers + `(` + infraCloud + ` (cloud )?` + clusterModifiers + `)?(` +
	infraObject + `|` + clusterPlatform + ` (in|on|в|на) (облаке )?` + infraCloud + `)`)

func MatchWorkflow(request string) string {
	name, _ := MatchChatRequest(request)
	return name
}

// MatchChatRequest distinguishes a Terraform teardown from an unmatched request.
// It needs local guidance, not a dialog or a model routing decision.
func MatchChatRequest(request string) (workflow string, terraformDestroy bool) {
	text := strings.ToLower(strings.Join(strings.Fields(request), " "))
	if qualifier.MatchString(text) || strings.Contains(text, "?") {
		return "", false
	}
	if infraDestroy.MatchString(text) && infraProvider.MatchString(text) && !clusterPart.MatchString(text) {
		return "", true
	}
	generic := workflowVerb.MatchString(text)
	for _, w := range workflows {
		switch w.name {
		case "infra", "provision", "destroy", "platform", "delivery", "rollout", "observe", "ops", "verify-cluster":
			// These workflows match their own leading verb and direct object.
		default:
			if !generic {
				continue
			}
		}
		if (w.name == "destroy" || w.name == "provision" || w.name == "infra") && clusterPart.MatchString(text) {
			continue
		}
		if w.name == "scale" && !scaleVerb.MatchString(text) || w.name == "fix" && !fixVerb.MatchString(text) {
			continue
		}
		if w.intent.MatchString(text) {
			// A qualifier such as "from scratch" can separate the cluster
			// from its cloud name. Do not fall back to Yandex in that case.
			if w.name == "provision" && infraProvider.MatchString(text) {
				return "infra", false
			}
			return w.name, false
		}
	}
	return "", false
}
