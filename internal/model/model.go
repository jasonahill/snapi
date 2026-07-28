package model

import "time"

type Namespace struct {
	Namespace string   `json:"namespace"`
	Type      string   `json:"type"`
	Source    string   `json:"source,omitempty"`
	Aliases   []string `json:"aliases,omitempty"`
	Static    bool     `json:"static"`
	Available bool     `json:"available"`
}

type NamespaceGraph struct {
	GeneratedAt time.Time   `json:"generated_at"`
	Namespaces  []Namespace `json:"namespaces"`
}

type Provider struct {
	Provider string   `json:"provider"`
	Aliases  []string `json:"aliases,omitempty"`
}

type ProviderGraph struct {
	GeneratedAt time.Time  `json:"generated_at"`
	Providers   []Provider `json:"providers"`
}

type Implementation struct {
	Provider      string   `json:"provider"`
	EntityType    string   `json:"entity_type"`
	EntityClass   string   `json:"entity_class"`
	InstanceType  string   `json:"instance_type,omitempty"`
	InstanceClass string   `json:"instance_class,omitempty"`
	Action        string   `json:"action"`
	Flavor        string   `json:"flavor,omitempty"`
	Command       []string `json:"command"`
	Stream        bool     `json:"stream,omitempty"`
}

type ImplementationGraph struct {
	GeneratedAt     time.Time        `json:"generated_at"`
	Implementations []Implementation `json:"implementations"`
}

type Object struct {
	ID            string            `json:"id"`
	Namespace     string            `json:"namespace"`
	Provider      string            `json:"provider,omitempty"`
	EntityType    string            `json:"entity_type"`
	EntityClass   string            `json:"entity_class"`
	InstanceType  string            `json:"instance_type,omitempty"`
	InstanceClass string            `json:"instance_class,omitempty"`
	Reference     string            `json:"reference,omitempty"`
	Application   string            `json:"application,omitempty"`
	Environment   string            `json:"environment,omitempty"`
	Type          string            `json:"type,omitempty"`
	Instance      string            `json:"instance,omitempty"`
	Group         string            `json:"group,omitempty"`
	Profile       string            `json:"profile,omitempty"`
	Region        string            `json:"region,omitempty"`
	Zone          string            `json:"zone,omitempty"`
	Status        string            `json:"status,omitempty"`
	Actions       []string          `json:"actions"`
	DefaultAction string            `json:"default_action,omitempty"`
	Flavors       []string          `json:"flavors,omitempty"`
	LogChannels   []string          `json:"log_channels,omitempty"`
	Members       []string          `json:"members,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

type ObjectGraph struct {
	GeneratedAt time.Time `json:"generated_at"`
	Objects     []Object  `json:"objects"`
}

type BootstrapState struct {
	SchemaVersion     int       `json:"schema_version"`
	CompletionVersion string    `json:"completion_version,omitempty"`
	DiscoveryVersion  int       `json:"discovery_version"`
	LastDiscovery     time.Time `json:"last_discovery,omitempty"`
	UpdatedAt         time.Time `json:"updated_at"`
}
