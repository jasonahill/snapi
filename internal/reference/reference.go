package reference

import (
	"fmt"
	"regexp"
	"strings"
)

type Kind string

const (
	Type     Kind = "type"
	Instance Kind = "instance"
)

type Reference struct {
	Raw         string
	Provider    string
	Application string
	Environment string
	Type        string
	Instance    string
	Kind        Kind
}

var (
	applicationPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	typePattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	instancePattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*-[0-9][0-9]$`)
)

func Parse(value string) (Reference, error) {
	parts := strings.SplitN(strings.TrimSpace(value), ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return Reference{}, fmt.Errorf("invalid reference %q: expected provider:application.environment.type-or-instance", value)
	}
	local := strings.Split(parts[1], ".")
	if len(local) != 3 {
		return Reference{}, fmt.Errorf("invalid reference %q: expected application.environment.type-or-instance", value)
	}

	ref := Reference{
		Raw:         value,
		Provider:    strings.ToLower(parts[0]),
		Application: strings.ToLower(local[0]),
		Environment: strings.ToLower(local[1]),
	}
	terminal := strings.ToLower(local[2])
	if !ValidApplication(ref.Application) || !ValidEnvironment(ref.Environment) {
		return Reference{}, fmt.Errorf("invalid reference %q", value)
	}
	if ValidInstance(terminal) {
		ref.Kind = Instance
		ref.Instance = terminal
		ref.Type = typeFromInstance(terminal)
		return ref, nil
	}
	if ValidType(terminal) {
		ref.Kind = Type
		ref.Type = terminal
		return ref, nil
	}
	return Reference{}, fmt.Errorf("invalid reference %q", value)
}

func ParseLocal(value string) (Reference, bool) {
	ref, err := Parse("provider:" + value)
	if err != nil {
		return Reference{}, false
	}
	ref.Provider = ""
	ref.Raw = value
	return ref, true
}

func InstanceID(application, environment, instance string) string {
	return strings.ToLower(application + "." + environment + "." + instance)
}

func GroupID(application, environment, typ string) string {
	return strings.ToLower(application + "." + environment + "." + typ)
}

func ValidApplication(value string) bool {
	return applicationPattern.MatchString(value)
}

func ValidEnvironment(value string) bool {
	switch value {
	case "sand", "test", "prev", "prod":
		return true
	default:
		return false
	}
}

func ValidType(value string) bool {
	return typePattern.MatchString(value)
}

func ValidInstance(value string) bool {
	return instancePattern.MatchString(value)
}

func typeFromInstance(value string) string {
	index := strings.LastIndex(value, "-")
	if index <= 0 {
		return value
	}
	return value[:index]
}
