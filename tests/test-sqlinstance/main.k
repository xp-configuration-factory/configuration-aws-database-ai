import models.io.upbound.dev.meta.v1alpha1 as metav1alpha1

import base64

_baseSpec = {
    compositionPath: "apis/composition-rds-metrics.yaml"
    xrdPath: "apis/definition.yaml"
    # The metrics step ends the render without these. They are not valid in AWS, so the metrics stay empty.
    functionCredentialsPath: "tests/test-credentials.yaml"
    timeoutSeconds: 60
    validate: False
}

_sqlInstance = lambda name: str, namespace: str, parameters: {str:any} -> {str:any} {
    {
        apiVersion = "aws.platform.upbound.io/v1alpha1"
        kind = "SQLInstance"
        metadata = {name = name, namespace = namespace}
        spec: {parameters = parameters}
    }
}

# The expectations are plain dicts, not models, for two reasons. A key in parentheses is an expression on the rendered
# object, which is how a test asserts that a field is absent, and a model can't hold it. And a model adds its own
# defaults to an expectation, so what is asserted would not be what is written here.
#
# They are put together with `|`. A block that more than one part has (metadata, spec, status) must be written with `:`,
# which merges: with `=` the last part replaces the block, and its other assertions are lost without an error.

# What every SQLInstance has after a render with exactly the three composed resources below. The region of the metrics is
# the one in the composition, not the one of the database.
_rendered = lambda name: str -> {str:any} {
    {
        spec: {crossplane = {"(length(resourceRefs))" = 3}}
        status: {performanceMetrics = {databaseName = name, region = "us-west-2"}}
    }
}
_readyCondition = "(conditions[?type == 'Ready'] | [0].status)"
_readyMessage = "(conditions[?type == 'Ready'] | [0].message)"
# The connection Secret is ready from the start, so it is not in this list.
_waiting = {
    status: {
        "${_readyCondition}" = "False"
        "${_readyMessage}" = "Unready resources: compositeSQLInstanceDbSubnetGroup, rds-instance"
    }
}

_composed = lambda apiVersion: str, kind: str, resourceName: str, name: str, namespace: str -> {str:any} {
    {
        apiVersion = apiVersion
        kind = kind
        metadata = {
            namespace = namespace
            annotations = {"crossplane.io/composition-resource-name" = resourceName}
            labels = {"crossplane.io/composite" = name}
            "(annotations.\"crossplane.io/external-name\" == null)" = True
        }
    }
}

_networkLabel = lambda networkId: str -> {str:any} {
    {matchLabels = {"networks.aws.platform.upbound.io/network-id" = networkId}}
}

_subnetGroup = lambda name: str, namespace: str, region: str, networkId: str -> {str:any} {
    _composed("rds.aws.m.upbound.io/v1beta1", "SubnetGroup", "compositeSQLInstanceDbSubnetGroup", name, namespace) | {
        metadata: {generateName = "${name}-"}
        spec: {
            forProvider = {
                description = "An excellent formation of subnetworks."
                region = region
                subnetIdSelector = _networkLabel(networkId)
            }
        }
    }
}

# forProvider: the fields that depend on the parameters of the SQLInstance.
_instance = lambda name: str, namespace: str, networkId: str, forProvider: {str:any} -> {str:any} {
    _composed("rds.aws.m.upbound.io/v1beta1", "Instance", "rds-instance", name, namespace) | {
        metadata: {generateName = "${name}-"}
        spec: {
            forProvider = {
                applyImmediately = True
                dbName = "upbound"
                dbSubnetGroupNameSelector = {matchControllerRef = True}
                identifier = name
                skipFinalSnapshot = True
                username = "masteruser"
                vpcSecurityGroupIdSelector = _networkLabel(networkId)
                **forProvider
            }
            writeConnectionSecretToRef = {name = "${name}-rds-conn"}
        }
    }
}

# The password is read from the namespace of the SQLInstance, whatever its passwordSecretRef says.
_passwordSecretRef = lambda name: str, key: str -> {str:any} {
    {name = name, key = key, "(namespace == null)" = True}
}
_noAutoGeneratePassword = {"(autoGeneratePassword == null)" = True}

_managed = lambda managementPolicies: [str], providerConfigName: str -> {str:any} {
    {
        spec: {
            managementPolicies = managementPolicies
            providerConfigRef = {kind = "ProviderConfig", name = providerConfigName}
        }
    }
}
_managedDefaults = _managed(["*"], "default")

_connectionSecret = lambda name: str, namespace: str -> {str:any} {
    _composed("v1", "Secret", "connection-secret", name, namespace) | {
        metadata: {name = "${name}-connection"}
        $type = "connection.crossplane.io/v1alpha1"
    }
}
_noData = {"(length(keys(data)))" = 0}

_observedParameters = {
    region = "eu-west-1"
    engine = "postgres"
    engineVersion = "17"
    storageGB = 20
    networkRef.id = "network-observed"
    passwordSecretRef = {name = "observed-password", key = "password"}
}
_observedNames = {
    Instance = "observed-instance"
    SubnetGroup = "observed-subnet-group"
}
# Mocks count as observed only if spec.crossplane.resourceRefs of the SQLInstance names them, they are in its namespace,
# and no other composite resource owns them. They are not in observedResources: from those, up writes references with a
# namespace into the SQLInstance, a field that they don't have in a namespaced API, and the function's typed model
# rejects it.
_observedSQLInstance = lambda name: str -> {str:any} {
    _sqlInstance(name, "team-b", _observedParameters) | {
        spec: {
            crossplane.resourceRefs = [
                {apiVersion = "rds.aws.m.upbound.io/v1beta1", kind = k, name = n} for k, n in _observedNames
            ]
        }
    }
}
_observed = lambda kind: str, resourceName: str -> {str:any} {
    {
        apiVersion = "rds.aws.m.upbound.io/v1beta1"
        kind = kind
        metadata = {
            name = _observedNames[kind]
            namespace = "team-b"
            annotations = {"crossplane.io/composition-resource-name" = resourceName}
        }
    }
}
_ready = {
    conditions = [
        {type = "Ready", status = "True", reason = "Available", lastTransitionTime = "2026-01-01T00:00:00Z"}
        {type = "Synced", status = "True", reason = "ReconcileSuccess", lastTransitionTime = "2026-01-01T00:00:00Z"}
    ]
}

_items = [
    metav1alpha1.CompositionTest{
        metadata.name: "test-mysql"
        spec = {
            **_baseSpec
            xrPath: "examples/mariadb-xr-rds-metrics.yaml"
            assertResources: [
                _sqlInstance("rds-metrics-database-ai-mysql", "database-team", {
                    autoGeneratePassword = True
                    engine = "mariadb"
                    engineVersion = "10.11"
                    instanceClass = "db.t3.micro"
                    managementPolicies = ["*"]
                    networkRef.id = "rds-metrics-database-ai-scale"
                    passwordSecretRef = {name = "mariadbsecret", key = "password"}
                    providerConfigName = "default"
                    publiclyAccessible = True
                    region = "us-west-2"
                    storageGB = 5
                }) | _rendered("rds-metrics-database-ai-mysql") | _waiting
                _subnetGroup("rds-metrics-database-ai-mysql", "database-team", "us-west-2", "rds-metrics-database-ai-scale") | _managedDefaults
                _instance("rds-metrics-database-ai-mysql", "database-team", "rds-metrics-database-ai-scale", {
                    allocatedStorage = 5
                    autoGeneratePassword = True
                    engine = "mariadb"
                    engineVersion = "10.11"
                    instanceClass = "db.t3.micro"
                    passwordSecretRef = _passwordSecretRef("mariadbsecret", "password")
                    publiclyAccessible = True
                    region = "us-west-2"
                }) | _managedDefaults
                _connectionSecret("rds-metrics-database-ai-mysql", "database-team") | _noData
            ]
        }
    }
    metav1alpha1.CompositionTest{
        metadata.name: "test-postgres"
        spec = {
            **_baseSpec
            xrPath: "examples/postgres-xr-rds-metrics.yaml"
            assertResources: [
                _sqlInstance("rds-metrics-database-ai-postgres", "default", {
                    engine = "postgres"
                    engineVersion = "18"
                    instanceClass = "db.t3.micro"
                    managementPolicies = ["*"]
                    networkRef.id = "rds-metrics-database-ai-scale"
                    passwordSecretRef = {name = "psqlsecret", key = "password"}
                    providerConfigName = "default"
                    publiclyAccessible = False
                    region = "us-west-2"
                    storageGB = 5
                }) | _rendered("rds-metrics-database-ai-postgres") | _waiting
                _subnetGroup("rds-metrics-database-ai-postgres", "default", "us-west-2", "rds-metrics-database-ai-scale") | _managedDefaults
                _instance("rds-metrics-database-ai-postgres", "default", "rds-metrics-database-ai-scale", {
                    **_noAutoGeneratePassword
                    allocatedStorage = 5
                    engine = "postgres"
                    engineVersion = "18"
                    instanceClass = "db.t3.micro"
                    passwordSecretRef = _passwordSecretRef("psqlsecret", "password")
                    publiclyAccessible = False
                    region = "us-west-2"
                }) | _managedDefaults
                _connectionSecret("rds-metrics-database-ai-postgres", "default") | _noData
            ]
        }
    }
    # Only what the API requires.
    metav1alpha1.CompositionTest{
        metadata.name: "test-defaults"
        spec = {
            **_baseSpec
            xr: _sqlInstance("plain", "team-a", {
                engine = "postgres"
                engineVersion = "16"
                networkRef.id = "network-plain"
                passwordSecretRef = {name = "plain-password", key = "pw"}
                region = "eu-north-1"
                storageGB = 30
            })
            assertResources: [
                _sqlInstance("plain", "team-a", {}) | _rendered("plain") | _waiting
                _subnetGroup("plain", "team-a", "eu-north-1", "network-plain") | _managedDefaults
                _instance("plain", "team-a", "network-plain", {
                    **_noAutoGeneratePassword
                    allocatedStorage = 30
                    engine = "postgres"
                    engineVersion = "16"
                    instanceClass = "db.t3.micro"
                    passwordSecretRef = _passwordSecretRef("plain-password", "pw")
                    publiclyAccessible = False
                    region = "eu-north-1"
                }) | _managedDefaults
                _connectionSecret("plain", "team-a") | _noData
            ]
        }
    }
    # Every parameter at a value that is neither the default nor the one of an example.
    metav1alpha1.CompositionTest{
        metadata.name: "test-parameters"
        spec = {
            **_baseSpec
            xr: _sqlInstance("orders", "team-a", {
                autoGeneratePassword = False
                engine = "mariadb"
                engineVersion = "11.4"
                instanceClass = "db.m7g.large"
                managementPolicies = ["Observe"]
                networkRef.id = "network-7"
                passwordSecretRef = {name = "orders-password", key = "admin", namespace = "elsewhere"}
                providerConfigName = "other"
                publiclyAccessible = True
                region = "eu-central-1"
                storageGB = 42
            })
            assertResources: [
                _sqlInstance("orders", "team-a", {}) | _rendered("orders") | _waiting
                _subnetGroup("orders", "team-a", "eu-central-1", "network-7") | _managed(["Observe"], "other")
                _instance("orders", "team-a", "network-7", {
                    allocatedStorage = 42
                    autoGeneratePassword = False
                    engine = "mariadb"
                    engineVersion = "11.4"
                    instanceClass = "db.m7g.large"
                    passwordSecretRef = _passwordSecretRef("orders-password", "admin")
                    publiclyAccessible = True
                    region = "eu-central-1"
                }) | _managed(["Observe"], "other")
                _connectionSecret("orders", "team-a") | _noData
            ]
        }
    }
    # An empty list of policies or name of a ProviderConfig counts as not set; the other empty values are passed on.
    metav1alpha1.CompositionTest{
        metadata.name: "test-empty-values"
        spec = {
            **_baseSpec
            xr: _sqlInstance("empty", "team-a", {
                engine = "postgres"
                engineVersion = ""
                instanceClass = ""
                managementPolicies = []
                networkRef.id = ""
                passwordSecretRef = {name = "", key = ""}
                providerConfigName = ""
                region = ""
                storageGB = 0
            })
            assertResources: [
                _sqlInstance("empty", "team-a", {}) | _rendered("empty") | _waiting
                _subnetGroup("empty", "team-a", "", "") | _managedDefaults
                _instance("empty", "team-a", "", {
                    allocatedStorage = 0
                    engine = "postgres"
                    engineVersion = ""
                    instanceClass = ""
                    passwordSecretRef = _passwordSecretRef("", "")
                    region = ""
                }) | _managedDefaults
                _connectionSecret("empty", "team-a") | _noData
            ]
        }
    }
    # The instance exists, but has no endpoint and no password yet.
    metav1alpha1.CompositionTest{
        metadata.name: "test-connection-secret-unpublished"
        spec = {
            **_baseSpec
            xr: _observedSQLInstance("unpublished")
            extraResources: [
                _observed("SubnetGroup", "compositeSQLInstanceDbSubnetGroup")
                _observed("Instance", "rds-instance") | {
                    spec.forProvider = {region = "eu-west-1", username = "observed-user"}
                }
            ]
            assertResources: [
                _sqlInstance("unpublished", "team-b", {}) | _rendered("unpublished") | _waiting
                _connectionSecret("unpublished", "team-b") | {
                    "(length(keys(data)))" = 5
                    data = {
                        endpoint = ""
                        host = ""
                        password = ""
                        port = base64.encode("3306")
                        username = base64.encode("observed-user")
                    }
                }
            ]
        }
    }
    metav1alpha1.CompositionTest{
        metadata.name: "test-connection-secret-published"
        spec = {
            **_baseSpec
            xr: _observedSQLInstance("published")
            extraResources: [
                _observed("SubnetGroup", "compositeSQLInstanceDbSubnetGroup") | {status = _ready}
                _observed("Instance", "rds-instance") | {
                    spec = {
                        forProvider = {region = "eu-west-1", username = "observed-user"}
                        writeConnectionSecretToRef = {name = "published-rds-conn"}
                    }
                    status = _ready | {
                        atProvider = {
                            address = "published.example.org"
                            endpoint = "published.example.org:5433"
                            port = 5433
                        }
                    }
                }
                # The connection details of the instance, as the provider writes them.
                {
                    apiVersion = "v1"
                    kind = "Secret"
                    metadata = {name = "published-rds-conn", namespace = "team-b"}
                    $type = "connection.crossplane.io/v1alpha1"
                    data = {password = base64.encode("observed-password-value")}
                }
            ]
            assertResources: [
                _sqlInstance("published", "team-b", {}) | _rendered("published") | {
                    status: {"${_readyCondition}" = "True"}
                }
                _connectionSecret("published", "team-b") | {
                    "(length(keys(data)))" = 5
                    data = {
                        endpoint = base64.encode("published.example.org:5433")
                        host = base64.encode("published.example.org")
                        password = base64.encode("observed-password-value")
                        port = base64.encode("5433")
                        username = base64.encode("observed-user")
                    }
                }
            ]
        }
    }
]
items = _items
