package planner

import "testing"

func TestWorkflowRequests(t *testing.T) {
	for _, tc := range []struct{ name, en, ru string }{
		{"infra", "Create cloud infrastructure", "Разверни инфраструктуру в облаке"},
		{"infra", "Create a cluster in AWS", "Разверни кластер в Selectel"},
		{"infra", "Create an EKS cluster", "Подними кластер с нуля в AWS"},
		{"infra", "Build a Kubernetes cluster from scratch on Azure", "Создай кластер GKE"},
		{"infra", "Please deploy a managed Kubernetes cluster on Google Cloud", "Подними мне кластер Kubernetes в VK Cloud"},
		{"infra", "Provision a k3s cluster in Azure", "Создайте кластер в GCP"},
		{"infra", "Set up an AWS cluster", "Разверните облачную инфраструктуру"},
		{"infra", "Spin up infrastructure from scratch on VK Cloud", "Разверни k3s в Селектеле"},
		{"", "Do not create cloud infrastructure", "Не создавай кластер в AWS"},
		{"", "Create a cluster in Azure?", "Разверни инфраструктуру в облаке?"},
		{"", "Create a cluster role in AWS", "Создай сервис Kubernetes в Selectel"},
		{"", "Check cloud infrastructure", "Проверь кластер в VK Cloud"},
		{"provision", "Provision a managed Kubernetes cluster in Yandex Cloud", "Разверни мне кластер Kubernetes в Яндекс Облаке"},
		{"provision", "Create a k3s cluster", "Подними k3s в Yandex Cloud"},
		{"provision", "Create infrastructure from scratch in Yandex Cloud", "Разверни мне инфраструктуру с нуля в Яндекс Облаке"},
		{"provision", "Provision infrastructure from scratch", "Подними инфраструктуру с нуля"},
		{"platform", "Deploy an application", "Разверни приложение"},
		{"platform", "Please deploy my Kubernetes app", "Разверните мне приложение в кластере"},
		{"delivery", "Set up CI/CD", "Настрой CI/CD"},
		{"delivery", "Please configure CI/CD for the app", "Настройте CI/CD для приложения"},
		{"rollout", "Update deployment image", "Обнови образ приложения"},
		{"rollout", "Please replace the application image", "Замени образ деплоймента"},
		{"observe", "Set up monitoring", "Настрой мониторинг"},
		{"observe", "Please set up cluster monitoring", "Настройте мне мониторинг кластера"},
		{"ops", "Plan cluster maintenance", "Спланируй обслуживание кластера"},
		{"verify-cluster", "Verify cluster readiness", "Проверь готовность кластера"},
		{"", "Do not check cluster readiness", "Не проверяй готовность кластера"},
		{"ops", "Please plan cluster maintenance for node demo", "Спланируйте обслуживание кластера для узла demo"},
		{"", "Do not set up monitoring", "Не настраивай мониторинг"},
		{"", "Plan cluster maintenance?", "Спланируй обслуживание кластера?"},
		{"", "Check monitoring", "Проверь мониторинг"},
		{"", "Check cluster maintenance", "Проверь обслуживание кластера"},
		{"", "Do not set up CI/CD", "Не настраивай CI/CD"},
		{"", "Update deployment image?", "Обнови образ приложения?"},
		{"", "Check the deployment image", "Проверь образ приложения"},
		{"ci", "Check CI/CD", "Проверь CI/CD"},
		{"checklist", "Create an application checklist", "Создай чек-лист приложения"},
		{"", "Do not deploy the application", "Не разворачивай приложение"},
		{"", "Deploy an application?", "Разверни приложение?"},
		{"destroy", "Destroy the Yandex Cloud cluster", "Удали кластер Kubernetes"},
		{"destroy", "Destroy a cluster in Yandex Cloud", "Удали кластер в Яндекс Облаке"},
		{"destroy", "Please tear down my cluster", "Уничтожь кластер k3s"},
		{"", "Do not destroy my cluster", "Не удаляй кластер"},
		{"", "Check Kubernetes", "Проверь кластер"},
		{"", "Delete a pod in the cluster", "Удали под в кластере"},
		{"", "delete Kubernetes pod", "Удали под Kubernetes"},
		{"", "Delete a Kubernetes cluster role", "Удали кластерную роль"},
		{"", "Remove cluster nodes", "Удали узлы кластера"},
		{"", "Remove my Kubernetes deployment", "Удали инфраструктуру с нуля"},
		{"", "Deploy a Kubernetes service", "Создай сервис Kubernetes"},
		{"", "Create a cluster?", "Создай кластер?"},
		{"scale", "Scale the deployment to three replicas", "Увеличь количество реплик до трёх"},
		{"incident", "Investigate an incident", "Разбери инцидент"},
		{"team", "Run a team investigation", "Запусти команду специалистов"},
		{"fix", "Fix the Dockerfile and create a pull request", "Исправь Dockerfile и создай pull request"},
		{"review", "Review staged changes", "Проверь сохранённый патч"},
		{"ci", "Check failed GitHub Actions jobs", "Проверь CI/CD"},
		{"checklist", "Create a release checklist", "Составь чек-лист релиза"},
		{"diagnose", "Diagnose a saved log", "Проверь файл с логами"},
		{"provider", "Switch provider", "Смени модель"},
		{"settings", "Show settings", "Покажи настройки"},
		{"models", "List local models", "Покажи список моделей"},
		{"check-api", "Check model API", "Проверь API модели"},
		{"sessions", "List saved sessions", "Покажи список сессий"},
		{"show-session", "Show a saved session", "Покажи сессию"},
		{"delete-session", "Delete a session", "Удали сессию"},
		{"prune-sessions", "Prune expired sessions", "Удали просроченные сессии"},
		{"resume", "Resume my session", "Возобнови сессию"},
		{"save", "Save this session", "Сохрани сессию"},
		{"rerun", "Repeat the last checks", "Повтори проверки"},
		{"clear", "Clear the history", "Очисти историю"},
		{"history", "Show chat history", "Покажи историю"},
		{"mcp", "Show MCP setup example", "Покажи пример MCP"},
		{"version", "Show CLI version", "Покажи версию программы"},
		{"help", "Show help", "Покажи справку"},
		{"", "Why did my deployment fail?", "Почему упал деплой?"},
		{"", "Do not scale the deployment", "Не увеличивай число реплик"},
		{"", "Check only Docker, not CI", "Проверь только Docker, без CI"},
		{"", "Check Kubernetes replicas", "Проверь реплики Kubernetes"},
		{"", "Check the rollout", "Проверь деплой"},
	} {
		for _, q := range []string{tc.en, tc.ru} {
			if got := MatchWorkflow(q); got != tc.name {
				t.Errorf("%q matched %q; want %q", q, got, tc.name)
			}
		}
	}
}

func TestTerraformDestroyRequests(t *testing.T) {
	for _, q := range []string{
		"Destroy a cluster in AWS", "Удали кластер в Selectel",
		"Remove the AKS cluster", "Удали кластер GKE",
		"Please tear down my managed Kubernetes cluster on Google Cloud",
		"Delete the Microsoft Azure cluster", "Снеси кластер Kubernetes в ВК",
		"Уничтожь кластер lab в Селектеле", "Remove VK Cloud infrastructure",
		"УДАЛИТЕ  k3s в GCP",
	} {
		if name, destroy := MatchChatRequest(q); name != "" || !destroy {
			t.Errorf("%q matched %q, terraformDestroy=%v", q, name, destroy)
		}
	}
	for _, q := range []string{
		"Check the AWS cluster", "Проверь кластер в Selectel",
		"Review the Terraform destroy plan for AWS", "Почему удалили кластер в GCP?",
		"Do not destroy the AWS cluster", "Удали кластер в Selectel?",
		"Delete a Kubernetes cluster role in AWS", "Remove Azure cluster nodes",
		"Delete a Kubernetes pod in AWS", "Удали под в кластере в Selectel",
	} {
		if name, destroy := MatchChatRequest(q); name != "" || destroy {
			t.Errorf("%q matched %q, terraformDestroy=%v", q, name, destroy)
		}
	}
}
