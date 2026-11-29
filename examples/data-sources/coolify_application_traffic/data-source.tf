data "coolify_application_traffic" "example" {
  application_uuid = coolify_application.example.uuid
  range            = "24h"
}
