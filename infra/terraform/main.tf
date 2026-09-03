resource "random_string" "suffix" {
  length  = 6
  upper   = false
  special = false
}

locals {
  prefix        = "${var.project_name}-${var.environment}"
  sqlserver_dsn = "sqlserver://${urlencode(var.sql_admin_login)}:${urlencode(var.sql_admin_password)}@${azurerm_mssql_server.main.fully_qualified_domain_name}:1433?database=${azurerm_mssql_database.main.name}&encrypt=true"
  tags = merge(var.tags, {
    application = var.project_name
    environment = var.environment
    managed-by  = "terraform"
  })
}

resource "azurerm_resource_group" "main" {
  name     = "rg-${local.prefix}"
  location = var.location
  tags     = local.tags
}

resource "azurerm_storage_account" "main" {
  name                     = substr(replace("st${var.project_name}${var.environment}${random_string.suffix.result}", "-", ""), 0, 24)
  resource_group_name      = azurerm_resource_group.main.name
  location                 = azurerm_resource_group.main.location
  account_tier             = "Standard"
  account_replication_type = "LRS"
  min_tls_version          = "TLS1_2"
  tags                     = local.tags
}

resource "azurerm_storage_container" "images" {
  name                  = "oshi-images"
  storage_account_id    = azurerm_storage_account.main.id
  container_access_type = "private"
}

resource "azurerm_storage_queue" "reminders" {
  name                 = "reminder-jobs"
  storage_account_name = azurerm_storage_account.main.name
}

resource "azurerm_container_registry" "main" {
  name                = substr(replace("acr${var.project_name}${var.environment}${random_string.suffix.result}", "-", ""), 0, 50)
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "Basic"
  admin_enabled       = false
  tags                = local.tags
}

resource "azurerm_mssql_server" "main" {
  name                         = "sql-${local.prefix}-${random_string.suffix.result}"
  resource_group_name          = azurerm_resource_group.main.name
  location                     = azurerm_resource_group.main.location
  version                      = "12.0"
  administrator_login          = var.sql_admin_login
  administrator_login_password = var.sql_admin_password
  minimum_tls_version          = "1.2"
  tags                         = local.tags
}

resource "azurerm_mssql_database" "main" {
  name        = "goal-line"
  server_id   = azurerm_mssql_server.main.id
  sku_name    = "Basic"
  max_size_gb = 2
  tags        = local.tags
}

resource "azurerm_mssql_firewall_rule" "allowed" {
  for_each = var.sql_firewall_rules

  name             = each.key
  server_id        = azurerm_mssql_server.main.id
  start_ip_address = each.value.start_ip
  end_ip_address   = each.value.end_ip
}

resource "azurerm_mssql_firewall_rule" "azure_services" {
  name             = "AllowAzureServices"
  server_id        = azurerm_mssql_server.main.id
  start_ip_address = "0.0.0.0"
  end_ip_address   = "0.0.0.0"
}

resource "azurerm_log_analytics_workspace" "main" {
  name                = "log-${local.prefix}"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  sku                 = "PerGB2018"
  retention_in_days   = 30
  tags                = local.tags
}

resource "azurerm_container_app_environment" "main" {
  name                       = "cae-${local.prefix}"
  resource_group_name        = azurerm_resource_group.main.name
  location                   = azurerm_resource_group.main.location
  log_analytics_workspace_id = azurerm_log_analytics_workspace.main.id
  tags                       = local.tags
}

resource "azurerm_user_assigned_identity" "containers" {
  name                = "id-${local.prefix}-containers"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  tags                = local.tags
}

resource "azurerm_role_assignment" "acr_pull" {
  scope                = azurerm_container_registry.main.id
  role_definition_name = "AcrPull"
  principal_id         = azurerm_user_assigned_identity.containers.principal_id
}

resource "azurerm_container_app" "api" {
  name                         = "ca-${local.prefix}-api"
  container_app_environment_id = azurerm_container_app_environment.main.id
  resource_group_name          = azurerm_resource_group.main.name
  revision_mode                = "Single"
  tags                         = local.tags

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.containers.id]
  }
  registry {
    server   = azurerm_container_registry.main.login_server
    identity = azurerm_user_assigned_identity.containers.id
  }
  secret {
    name  = "line-secret"
    value = var.line_channel_secret
  }
  secret {
    name  = "line-token"
    value = var.line_channel_access_token
  }
  secret {
    name  = "gemini-key"
    value = var.gemini_api_key
  }
  secret {
    name  = "youtube-key"
    value = var.youtube_api_key
  }
  secret {
    name  = "storage-connection"
    value = azurerm_storage_account.main.primary_connection_string
  }
  secret {
    name  = "sqlserver-dsn"
    value = local.sqlserver_dsn
  }

  ingress {
    external_enabled = true
    target_port      = 8080
    transport        = "auto"
    traffic_weight {
      percentage      = 100
      latest_revision = true
    }
  }
  template {
    min_replicas = 1
    max_replicas = 3
    container {
      name   = "api"
      image  = var.api_image
      cpu    = 0.5
      memory = "1Gi"
      env {
        name  = "APP_ENV"
        value = "production"
      }
      env {
        name  = "BASE_URL"
        value = var.base_url
      }
      env {
        name        = "LINE_CHANNEL_SECRET"
        secret_name = "line-secret"
      }
      env {
        name        = "LINE_CHANNEL_ACCESS_TOKEN"
        secret_name = "line-token"
      }
      env {
        name        = "GEMINI_API_KEY"
        secret_name = "gemini-key"
      }
      env {
        name        = "YOUTUBE_API_KEY"
        secret_name = "youtube-key"
      }
      env {
        name        = "AZURE_STORAGE_CONNECTION_STRING"
        secret_name = "storage-connection"
      }
      env {
        name        = "SQLSERVER_DSN"
        secret_name = "sqlserver-dsn"
      }
      env {
        name  = "AZURE_BLOB_CONTAINER"
        value = azurerm_storage_container.images.name
      }
      env {
        name  = "APP_TIMEZONE"
        value = "Asia/Tokyo"
      }
    }
  }
  depends_on = [azurerm_role_assignment.acr_pull]
}

resource "azurerm_container_app" "scheduler" {
  name                         = "ca-${local.prefix}-scheduler"
  container_app_environment_id = azurerm_container_app_environment.main.id
  resource_group_name          = azurerm_resource_group.main.name
  revision_mode                = "Single"
  tags                         = local.tags
  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.containers.id]
  }
  registry {
    server   = azurerm_container_registry.main.login_server
    identity = azurerm_user_assigned_identity.containers.id
  }
  secret {
    name  = "storage-connection"
    value = azurerm_storage_account.main.primary_connection_string
  }
  secret {
    name  = "sqlserver-dsn"
    value = local.sqlserver_dsn
  }
  template {
    min_replicas = 1
    max_replicas = 1
    container {
      name   = "scheduler"
      image  = var.scheduler_image
      cpu    = 0.25
      memory = "0.5Gi"
      env {
        name  = "APP_ENV"
        value = "production"
      }
      env {
        name        = "AZURE_STORAGE_CONNECTION_STRING"
        secret_name = "storage-connection"
      }
      env {
        name        = "SQLSERVER_DSN"
        secret_name = "sqlserver-dsn"
      }
      env {
        name  = "AZURE_QUEUE_NAME"
        value = azurerm_storage_queue.reminders.name
      }
      env {
        name  = "APP_TIMEZONE"
        value = "Asia/Tokyo"
      }
    }
  }
  depends_on = [azurerm_role_assignment.acr_pull]
}

resource "azurerm_container_app" "worker" {
  name                         = "ca-${local.prefix}-worker"
  container_app_environment_id = azurerm_container_app_environment.main.id
  resource_group_name          = azurerm_resource_group.main.name
  revision_mode                = "Single"
  tags                         = local.tags
  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.containers.id]
  }
  registry {
    server   = azurerm_container_registry.main.login_server
    identity = azurerm_user_assigned_identity.containers.id
  }
  secret {
    name  = "line-token"
    value = var.line_channel_access_token
  }
  secret {
    name  = "storage-connection"
    value = azurerm_storage_account.main.primary_connection_string
  }
  secret {
    name  = "sqlserver-dsn"
    value = local.sqlserver_dsn
  }
  template {
    min_replicas = 1
    max_replicas = 3
    container {
      name   = "worker"
      image  = var.worker_image
      cpu    = 0.25
      memory = "0.5Gi"
      env {
        name  = "APP_ENV"
        value = "production"
      }
      env {
        name        = "LINE_CHANNEL_ACCESS_TOKEN"
        secret_name = "line-token"
      }
      env {
        name        = "AZURE_STORAGE_CONNECTION_STRING"
        secret_name = "storage-connection"
      }
      env {
        name        = "SQLSERVER_DSN"
        secret_name = "sqlserver-dsn"
      }
      env {
        name  = "AZURE_QUEUE_NAME"
        value = azurerm_storage_queue.reminders.name
      }
    }
  }
  depends_on = [azurerm_role_assignment.acr_pull]
}
