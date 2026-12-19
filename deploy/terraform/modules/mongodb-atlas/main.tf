# One free M0 cluster in its own Atlas project (ADR 0009). Services sign in
# with their Lambda's IAM role, so there are no passwords: each service's
# database user is created with its Lambda (modules/service-lambda), limited
# to the service's own database (ADR 0003).

terraform {
  required_providers {
    mongodbatlas = {
      source = "mongodb/mongodbatlas"
    }
  }
}

resource "mongodbatlas_project" "this" {
  name   = var.name
  org_id = var.org_id
}

# Lambda has no fixed outbound address without a NAT gateway (ADR 0009), so
# any address may try; it still needs an IAM role Atlas trusts.
resource "mongodbatlas_project_ip_access_list" "anywhere" {
  project_id = mongodbatlas_project.this.id
  cidr_block = "0.0.0.0/0"
  comment    = "Lambda has no fixed address (ADR 0009)"
}

resource "mongodbatlas_advanced_cluster" "this" {
  project_id   = mongodbatlas_project.this.id
  name         = var.name
  cluster_type = "REPLICASET"

  # Prod can't be deleted from the Atlas console by mistake (ADR 0024).
  termination_protection_enabled = var.termination_protection

  replication_specs = [
    {
      region_configs = [
        {
          provider_name         = "TENANT"
          backing_provider_name = "AWS"
          region_name           = var.region
          priority              = 7

          electable_specs = {
            instance_size = "M0"
          }
        }
      ]
    }
  ]

  # Holds the environment's data: organisations, flags and SDK keys.
  lifecycle {
    prevent_destroy = true
  }
}
