# The managed sign-in pages in the brand (ADR 0018), to look like the app's
# landing page: the logo on a white card on sky, ink pill buttons that turn
# chick when you point at them. Cognito picks the fonts; it can't load ours.
#
# Settings follow Cognito's managed login branding schema, colours as
# rrggbbaa. Anything left out keeps Cognito's default. The logo and favicon
# are copies of apps/web/public's, without the attributes Cognito refuses
# in SVGs (role, aria-label). The logo's viewBox is taller than the web
# app's, because Cognito refuses logos wider than 4:1.
#
# Changing an asset replaces the style: the sign-in pages are unstyled
# between the delete and the create, and stay so if the create fails.

locals {
  brand = {
    ink      = "0b2e3bff"
    ink_soft = "3a5661ff"
    paper    = "f6fbfbff"
    sky      = "9adfe0ff"
    sky_pale = "d5f2f2ff"
    chick    = "ffcb2dff"
    line     = "cfe3e5ff"
    link     = "1f6473ff"
    white    = "ffffffff"
  }
}

resource "aws_cognito_managed_login_branding" "this" {
  client_id    = aws_cognito_user_pool_client.web.id
  user_pool_id = aws_cognito_user_pool.this.id

  asset {
    bytes      = filebase64("${path.module}/branding/logo.svg")
    category   = "FORM_LOGO"
    color_mode = "LIGHT"
    extension  = "SVG"
  }

  asset {
    bytes      = filebase64("${path.module}/branding/favicon.svg")
    category   = "FAVICON_SVG"
    color_mode = "LIGHT"
    extension  = "SVG"
  }

  settings = jsonencode({
    categories = {
      form = {
        displayGraphics = true
        location        = { horizontal = "CENTER", vertical = "CENTER" }
      }
      global = {
        colorSchemeMode = "LIGHT"
        pageHeader      = { enabled = false }
        pageFooter      = { enabled = false }
        spacingDensity  = "REGULAR"
      }
    }

    componentClasses = {
      buttons = { borderRadius = 20.0 }
      divider = { lightMode = { borderColor = local.brand.line } }
      dropDown = {
        borderRadius = 10.0
        lightMode = {
          defaults = { itemBackgroundColor = local.brand.white }
          hover    = { itemBackgroundColor = local.brand.paper, itemBorderColor = local.brand.ink_soft, itemTextColor = local.brand.ink }
          match    = { itemBackgroundColor = local.brand.sky_pale, itemTextColor = local.brand.ink }
        }
      }
      focusState = { lightMode = { borderColor = local.brand.ink } }
      input = {
        borderRadius = 10.0
        lightMode = {
          defaults         = { backgroundColor = local.brand.white, borderColor = local.brand.line }
          placeholderColor = local.brand.ink_soft
        }
      }
      inputDescription = { lightMode = { textColor = local.brand.ink_soft } }
      inputLabel       = { lightMode = { textColor = local.brand.ink } }
      link = {
        lightMode = {
          defaults = { textColor = local.brand.link }
          hover    = { textColor = local.brand.ink }
        }
      }
      optionControls = {
        lightMode = {
          defaults = { backgroundColor = local.brand.white, borderColor = local.brand.ink_soft }
          selected = { backgroundColor = local.brand.ink, foregroundColor = local.brand.white }
        }
      }
    }

    components = {
      favicon = { enabledTypes = ["SVG"] }
      form = {
        backgroundImage = { enabled = false }
        borderRadius    = 16.0
        lightMode       = { backgroundColor = local.brand.white, borderColor = local.brand.line }
        logo            = { enabled = true, formInclusion = "IN", location = "CENTER", position = "TOP" }
      }
      pageBackground = {
        image     = { enabled = false }
        lightMode = { color = local.brand.sky }
      }
      pageText = {
        lightMode = {
          headingColor     = local.brand.ink
          bodyColor        = local.brand.ink
          descriptionColor = local.brand.ink_soft
        }
      }
      primaryButton = {
        lightMode = {
          defaults = { backgroundColor = local.brand.ink, textColor = local.brand.white }
          hover    = { backgroundColor = local.brand.chick, textColor = local.brand.ink }
          active   = { backgroundColor = local.brand.chick, textColor = local.brand.ink }
        }
      }
      secondaryButton = {
        lightMode = {
          defaults = { backgroundColor = local.brand.white, borderColor = local.brand.ink, textColor = local.brand.ink }
          hover    = { backgroundColor = local.brand.sky_pale, borderColor = local.brand.ink, textColor = local.brand.ink }
          active   = { backgroundColor = local.brand.sky_pale, borderColor = local.brand.ink, textColor = local.brand.ink }
        }
      }
    }
  })
}
