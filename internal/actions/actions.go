package actions

const (
	Connect     = "connect"
	Describe    = "describe"
	Status      = "status"
	Health      = "health"
	Diagnostics = "diagnostics"
	List        = "list"
	Logs        = "logs"
	Metrics     = "metrics"
	Deploy      = "deploy"
	Rollback    = "rollback"
	Delete      = "delete"
	Download    = "download"
	Upload      = "upload"
	Query       = "query"
	Verify      = "verify"
)

const (
	EntityCompute = "compute"
	EntityStorage = "storage"
	EntityData    = "data"
	EntityApp     = "application"
	EntityNetwork = "network"
	EntityDNS     = "dns"

	ClassInstance = "instance"
	ClassGroup    = "group"
	ClassObject   = "object"
	ClassKV       = "kv"
	ClassDatabase = "database"
	ClassApp      = "application"
	ClassStatic   = "static"
	ClassTunnel   = "tunnel"
	ClassDomain   = "domain"
)

var computeInstance = []string{
	Connect,
	Describe,
	Status,
	Diagnostics,
	Start,
	Stop,
	Restart,
}

var computeGroup = []string{
	Describe,
	Logs,
}

const (
	Start   = "start"
	Stop    = "stop"
	Restart = "restart"
)

var objectStorageBucket = []string{
	Describe,
}

var keyValueNamespace = []string{
	Describe,
}

var database = []string{
	Describe,
}

var application = []string{
	Describe,
}

var domain = []string{
	Describe,
}

func ForEntity(entityType, entityClass string) []string {
	switch {
	case entityType == EntityCompute && entityClass == ClassInstance:
		return clone(computeInstance)
	case entityType == EntityCompute && entityClass == ClassGroup:
		return clone(computeGroup)
	case entityType == EntityStorage && entityClass == ClassObject:
		return clone(objectStorageBucket)
	case entityType == EntityStorage && entityClass == ClassKV:
		return clone(keyValueNamespace)
	case entityType == EntityData && entityClass == ClassDatabase:
		return clone(database)
	case entityType == EntityApp && (entityClass == ClassApp || entityClass == ClassStatic):
		return clone(application)
	case entityType == EntityNetwork && entityClass == ClassTunnel:
		return clone(application)
	case entityType == EntityDNS && entityClass == ClassDomain:
		return clone(domain)
	default:
		return nil
	}
}

func DefaultForEntity(entityType, entityClass string) string {
	switch {
	case entityType == EntityCompute && entityClass == ClassInstance:
		return Connect
	case entityType == EntityCompute && entityClass == ClassGroup:
		return Describe
	case entityType == EntityStorage && entityClass == ClassObject,
		entityType == EntityStorage && entityClass == ClassKV,
		entityType == EntityData && entityClass == ClassDatabase,
		entityType == EntityApp && (entityClass == ClassApp || entityClass == ClassStatic),
		entityType == EntityNetwork && entityClass == ClassTunnel,
		entityType == EntityDNS && entityClass == ClassDomain:
		return Describe
	default:
		return ""
	}
}

func ForKind(kind string) []string {
	entityType, entityClass := splitKind(kind)
	return ForEntity(entityType, entityClass)
}

func DefaultForKind(kind string) string {
	entityType, entityClass := splitKind(kind)
	return DefaultForEntity(entityType, entityClass)
}

func splitKind(kind string) (string, string) {
	switch kind {
	case "compute.instance":
		return EntityCompute, ClassInstance
	case "compute.group":
		return EntityCompute, ClassGroup
	case "storage.object":
		return EntityStorage, ClassObject
	case "storage.kv":
		return EntityStorage, ClassKV
	case "data.database":
		return EntityData, ClassDatabase
	case "application":
		return EntityApp, ClassApp
	case "application.static":
		return EntityApp, ClassStatic
	case "network.tunnel":
		return EntityNetwork, ClassTunnel
	case "dns.domain":
		return EntityDNS, ClassDomain
	default:
		return "", ""
	}
}

func clone(values []string) []string {
	return append([]string(nil), values...)
}
