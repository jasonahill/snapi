package model

import "time"

type Object struct {
	ID            string   `json:"id"`
	Provider      string   `json:"provider"`
	Kind          string   `json:"kind"`
	Reference     string   `json:"reference,omitempty"`
	Region        string   `json:"region,omitempty"`
	Zone          string   `json:"zone,omitempty"`
	Status        string   `json:"status,omitempty"`
	Actions       []string `json:"actions"`
	DefaultAction string   `json:"default_action,omitempty"`
	Flavors       []string `json:"flavors,omitempty"`
}

type Cache struct {
	GeneratedAt time.Time `json:"generated_at"`
	Objects     []Object  `json:"objects"`
}
