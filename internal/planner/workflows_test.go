package planner

import "testing"

func TestWorkflowRequests(t *testing.T) {
	for _, tc := range []struct{ name, en, ru string }{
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
		{"", "Do not set up CI/CD", "Не настраивай CI/CD"},
		{"", "Update deployment image?", "Обнови образ приложения?"},
		{"", "Check the deployment image", "Проверь образ приложения"},
		{"ci", "Check CI/CD", "Проверь CI/CD"},
		{"checklist", "Create an application checklist", "Создай чек-лист приложения"},
		{"", "Do not deploy the application", "Не разворачивай приложение"},
		{"", "Deploy an application?", "Разверни приложение?"},
		{"destroy", "Destroy the Yandex Cloud cluster", "Удали кластер Kubernetes"},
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
