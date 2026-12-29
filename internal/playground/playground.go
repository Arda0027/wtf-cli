package playground

import (
	"fmt"
	"strings"

	"github.com/wtf-cli/wtf-cli/internal/analyzer"
	"github.com/wtf-cli/wtf-cli/internal/security"
)

// Scenario represents a deterministic simulated error demonstration.
type Scenario struct {
	Topic       string
	Title       string
	CommandRun  string
	SampleError string
	Diagnosis   analyzer.Diagnosis
	Risk        security.Assessment
}

var scenarios = map[string]Scenario{
	"git": {
		Topic:      "git",
		Title:      "Git Merge Conflict During Feature Rebase",
		CommandRun: "$ git merge origin/main",
		SampleError: `Auto-merging internal/server/router.go
CONFLICT (content): Merge conflict in internal/server/router.go
Automatic merge failed; fix conflicts and then commit the result.`,
	},
	"docker": {
		Topic:      "docker",
		Title:      "Docker Container Port Binding Failure",
		CommandRun: "$ docker compose up -d",
		SampleError: `Error response from daemon: driver failed programming external connectivity on endpoint web-api-1:
Bind for 0.0.0.0:8080 failed: port is already allocated`,
	},
	"python": {
		Topic:      "python",
		Title:      "Python Missing Virtualenv Module",
		CommandRun: "$ python app.py",
		SampleError: `Traceback (most recent call last):
  File "app.py", line 4, in <module>
    import fastapi
ModuleNotFoundError: No module named 'fastapi'`,
	},
	"npm": {
		Topic:      "npm",
		Title:      "npm Peer Dependency Conflict (ERESOLVE)",
		CommandRun: "$ npm install",
		SampleError: `npm ERR! code ERESOLVE
npm ERR! ERESOLVE unable to resolve dependency tree
npm ERR! While resolving: web-dashboard@1.4.0
npm ERR! Found: react@19.0.0
npm ERR! Could not resolve dependency: peer react@"^18.0.0" from recharts@2.12.7`,
	},
	"go": {
		Topic:      "go",
		Title:      "Go Test Assertion Failure",
		CommandRun: "$ go test ./...",
		SampleError: `--- FAIL: TestTokenExpiry (0.01s)
    auth_test.go:42: expected status 401, got 200
FAIL	github.com/example/service/auth	0.241s`,
	},
	"k8s": {
		Topic:      "k8s",
		Title:      "Kubernetes ImagePullBackOff",
		CommandRun: "$ kubectl get pods",
		SampleError: `NAME                        READY   STATUS             RESTARTS   AGE
api-server-6d8f7b9c-x7k2m   0/1     ImagePullBackOff   0          2m`,
	},
}

// Topics returns the list of supported demo topic names.
func Topics() []string {
	return []string{"git", "docker", "python", "npm", "go", "k8s"}
}

// Get returns a deterministic simulated scenario for the requested topic.
// No live AI call or system modification is performed.
func Get(topic string) (Scenario, error) {
	key := strings.ToLower(strings.TrimSpace(topic))
	if key == "" {
		key = "npm"
	}
	sc, ok := scenarios[key]
	if !ok {
		return Scenario{}, fmt.Errorf("unknown demo topic %q (available: %s)", topic, strings.Join(Topics(), ", "))
	}
	sc.Diagnosis = analyzer.Analyze(sc.SampleError)
	sc.Risk = security.EvaluateCommand(sc.Diagnosis.Command)
	return sc, nil
}
