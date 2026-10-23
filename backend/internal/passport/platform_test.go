package passport

import (
	"reflect"
	"testing"
)

const pilotPRD = `# PRD: pilot

## 5. Assumptions & Constraints

### Constraints

* **Хостинг:** [Cloud.ru](http://Cloud.ru). Модели только в контуре [Cloud.ru](http://Cloud.ru).
* Код и SQL-запросы студента выполняются в изолированной среде без доступа в сеть.

## 6. Non-Functional Requirements

### 6.5 NFR-аудит

- [ ] внешние API разрешены · \[x\] только on-premise LLM — внешние API запрещены
- [x] переменные .env · \[ \] HashiCorp Vault — секреты храним в сервисе управления секретами Cloud.ru, Vault не разворачиваем
работа 24/7 во всех средах · \[x\] авто-тушение тестовых сред ночью

**F. Среды развёртывания**

- [x] две (Dev, Prod) · \[ \] четыре и более — вторая среда в пилоте — демо-стенд
- [x] использование Serverless-компонентов, контейнеры K8s

## 7. Среда развёртывания

| Облачный провайдер | [Cloud.ru](http://Cloud.ru) | Модели только в контуре |

#### EP-07-ST-01: Среды

Разворачиваем среду разработки и демо-среду в Cloud.ru.
`

func TestDetectPlatformPilot(t *testing.T) {
	p := DetectPlatform(pilotPRD)
	if p.Provider != "Cloud.ru" {
		t.Fatalf("provider = %q", p.Provider)
	}
	if got := p.Sources["provider"].Section; got != "§5 Constraints" {
		t.Errorf("provider cited from %q, want the first hosting statement", got)
	}
	if !reflect.DeepEqual(p.Environments, []string{"dev", "demo"}) {
		t.Errorf("environments = %v, want [dev demo]", p.Environments)
	}
	if !p.AutoShutdown || !p.Sandbox || !p.Kubernetes {
		t.Errorf("autoShutdown=%v sandbox=%v k8s=%v", p.AutoShutdown, p.Sandbox, p.Kubernetes)
	}
	if p.Secrets != "Cloud.ru Secret Manager" {
		t.Errorf("secrets = %q", p.Secrets)
	}
	if p.Region != "" {
		t.Errorf("region = %q, PRD names none", p.Region)
	}
}

func TestDetectPlatformEmpty(t *testing.T) {
	p := DetectPlatform("# PRD\n\nСервис заявок для менеджеров.\n")
	if p.Provider != "" || len(p.Environments) != 0 || p.Sources != nil {
		t.Fatalf("expected no facts, got %+v", p)
	}
}

func TestDetectPlatformDeploymentTopology(t *testing.T) {
	p := DetectPlatform(`
CI/CD пайплайн собирает образы в Harbor container registry.
Входной HTTPS-трафик идёт через балансировщик на домен app.example.ru во внутренней сети.
Сертификаты TLS выпускает провайдер. Доступ разграничивается через RBAC, согласованный с безопасностью заказчика.
Приложение размещается на VM: 4 vCPU и 16 GB RAM. Мониторинг: Prometheus и Grafana.
Резервное копирование БД выполняется ежедневно.
`)
	if p.Registry == "" || p.CICD == "" || !p.LoadBalancer || p.Certificates == "" || !p.VMs || p.Monitoring == "" {
		t.Fatalf("deployment facts are incomplete: %+v", p)
	}
	if p.Network != "Внутренняя сеть" || p.Access == "" || !p.CustomerSecurity || p.Backups == "" {
		t.Fatalf("network/security facts are incomplete: %+v", p)
	}
	if len(p.Domains) != 1 || p.Domains[0] != "app.example.ru" || p.Sizing == "" {
		t.Fatalf("domains/sizing = %v / %q", p.Domains, p.Sizing)
	}
}

func TestDetectPlatformKeepsIndependentNetworkProperties(t *testing.T) {
	p := DetectPlatform("Внутренняя сеть; исходящий доступ в интернет только через proxy. Публичный вход запрещён.")
	if p.NetworkProfile.Ingress != "private" || p.NetworkProfile.Egress != "proxy" || p.NetworkProfile.Segment != "internal" {
		t.Fatalf("network profile = %+v", p.NetworkProfile)
	}
}

func TestDetectPlatformDoesNotInferCertificateOrDisableRequiredBackups(t *testing.T) {
	p := DetectPlatform("HTTPS используется на входе. Backup required ежедневно.")
	if p.Certificates != "" {
		t.Fatalf("HTTPS must not imply certificate issuance: %+v", p)
	}
	if p.Backups != "Резервное копирование" {
		t.Fatalf("required backup = %q", p.Backups)
	}
}

func TestDetectPlatformExcludedProvider(t *testing.T) {
	p := DetectPlatform("Размещение: Yandex Cloud, регион ru-central1.\nAWS запрещён политикой безопасности.\n")
	if p.Provider != "Yandex Cloud" || p.Region != "ru-central1" {
		t.Fatalf("got %q %q", p.Provider, p.Region)
	}
}

func TestParseSections(t *testing.T) {
	s := ParseSections(pilotPRD)
	ids := []string{}
	for _, x := range s {
		ids = append(ids, x.ID)
	}
	want := []string{"PRD: pilot", "§5", "§5 Constraints", "§6", "§6.5", "§7", "EP-07-ST-01"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	if sec, ok := SectionAt(s, 9); !ok || sec.ID != "§5 Constraints" {
		t.Errorf("SectionAt(9) = %v", sec.ID)
	}
}

// "Входит: … Не входит: промышленная эксплуатация" — прод не среда пилота.
func TestDetectPlatformIgnoresExcludedEnvironments(t *testing.T) {
	prd := "## 4. Эпики\n- Входит: среды в Cloud.ru (dev и демо-стенд). Не входит: промышленная эксплуатация.\n"
	p := DetectPlatform(prd)
	for _, e := range p.Environments {
		if e == "prod" {
			t.Fatalf("excluded prod detected: %v", p.Environments)
		}
	}
	if len(p.Environments) != 2 {
		t.Fatalf("environments: %v", p.Environments)
	}
}
