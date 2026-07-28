package reference

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var componentPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type LocalReference struct {
	Server      string `json:"server"`
	Environment string `json:"environment"`
	Type        string `json:"type"`
	Instance    int    `json:"instance"`
}

type LocalBuildReference struct {
	Server      string `json:"server"`
	Environment string `json:"environment"`
	Type        string `json:"type"`
}

func NewLocalReference(server, environment, serverType string, instance int) (LocalReference, error) {
	value := LocalReference{
		Server:      strings.ToLower(strings.TrimSpace(server)),
		Environment: strings.ToLower(strings.TrimSpace(environment)),
		Type:        strings.ToLower(strings.TrimSpace(serverType)),
		Instance:    instance,
	}
	if err := value.Validate(); err != nil {
		return LocalReference{}, err
	}
	return value, nil
}

func ParseLocalReference(value string) (LocalReference, error) {
	if !strings.HasPrefix(strings.ToLower(value), "local:") {
		return LocalReference{}, fmt.Errorf("invalid local reference %q: expected local:<server>.<environment>.<type>-<instance>", value)
	}
	parts := strings.Split(value[len("local:"):], ".")
	if len(parts) != 3 {
		return LocalReference{}, fmt.Errorf("invalid local reference %q: expected three identity components", value)
	}
	typeInstance := parts[2]
	separator := strings.LastIndex(typeInstance, "-")
	if separator < 1 || separator == len(typeInstance)-1 {
		return LocalReference{}, fmt.Errorf("invalid local reference %q: missing instance", value)
	}
	instance, err := strconv.Atoi(typeInstance[separator+1:])
	if err != nil {
		return LocalReference{}, fmt.Errorf("invalid local reference %q: instance must be a positive integer", value)
	}
	return NewLocalReference(parts[0], parts[1], typeInstance[:separator], instance)
}

func NewLocalBuildReference(server, environment, serverType string) (LocalBuildReference, error) {
	value := LocalBuildReference{
		Server:      strings.ToLower(strings.TrimSpace(server)),
		Environment: strings.ToLower(strings.TrimSpace(environment)),
		Type:        strings.ToLower(strings.TrimSpace(serverType)),
	}
	if err := validateComponents(value.Server, value.Environment, value.Type); err != nil {
		return LocalBuildReference{}, err
	}
	if suffix := strings.LastIndex(value.Type, "-"); suffix > 0 {
		if _, err := strconv.Atoi(value.Type[suffix+1:]); err == nil {
			return LocalBuildReference{}, fmt.Errorf("invalid build reference: omit the instance suffix")
		}
	}
	return value, nil
}

func ParseLocalBuildReference(value string) (LocalBuildReference, error) {
	if !strings.HasPrefix(strings.ToLower(value), "local:") {
		return LocalBuildReference{}, fmt.Errorf("invalid local build reference %q: expected local:<server>.<environment>.<type>", value)
	}
	parts := strings.Split(value[len("local:"):], ".")
	if len(parts) != 3 {
		return LocalBuildReference{}, fmt.Errorf("invalid local build reference %q: expected three identity components", value)
	}
	return NewLocalBuildReference(parts[0], parts[1], parts[2])
}

func (r LocalBuildReference) Identity() string {
	return fmt.Sprintf("%s.%s.%s", r.Server, r.Environment, r.Type)
}

func (r LocalBuildReference) String() string { return "local:" + r.Identity() }

func (r LocalReference) Validate() error {
	if err := validateComponents(r.Server, r.Environment, r.Type); err != nil {
		return err
	}
	if r.Instance < 1 {
		return fmt.Errorf("invalid instance %d: must be a positive integer", r.Instance)
	}
	return nil
}

func validateComponents(server, environment, serverType string) error {
	for label, value := range map[string]string{
		"server name": server,
		"environment": environment,
		"server type": serverType,
	} {
		if !componentPattern.MatchString(value) {
			return fmt.Errorf("invalid %s %q: use lowercase letters, digits, and hyphens", label, value)
		}
	}
	switch environment {
	case "sand", "test", "prev", "prod":
	default:
		return fmt.Errorf("invalid environment %q: expected sand, test, prev, or prod", environment)
	}
	return nil
}

func NormalizeName(label, value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if !componentPattern.MatchString(value) {
		return "", fmt.Errorf("invalid %s %q: use lower-dash case with letters and digits", label, value)
	}
	return value, nil
}

func (r LocalReference) Identity() string {
	return fmt.Sprintf("%s.%s.%s-%02d", r.Server, r.Environment, r.Type, r.Instance)
}

func (r LocalReference) String() string { return "local:" + r.Identity() }

func (r LocalReference) LaunchdLabel() string { return "snapi.local." + r.Identity() }
