// CloudFront Function on the web app's requests (not /api/*, which goes
// straight to API Gateway). Terraform renders it with templatefile.
//
// 1. If the site has a password (dev, ADR 0019), a request without it gets
//    401 and the browser's sign-in prompt. The API doesn't run this function:
//    it has its own sign-in, and the app sends its own Authorization header.
// 2. The app is one page: a path without a file extension, like
//    /projects/123, gets index.html, and the app routes it. Doing it here
//    rather than with error pages keeps real 404s for files.

// "Basic " + base64("username:password"), or "" for no password.
var expectedAuthorization = "${expected_authorization}";

function handler(event) {
  var request = event.request;

  if (expectedAuthorization !== "") {
    var given = request.headers.authorization ? request.headers.authorization.value : "";
    if (given !== expectedAuthorization) {
      return {
        statusCode: 401,
        statusDescription: "Unauthorized",
        headers: {
          "www-authenticate": { value: 'Basic realm="Togglenest dev", charset="UTF-8"' },
          "cache-control": { value: "no-store" },
        },
      };
    }
  }

  var last = request.uri.split("/").pop();
  if (last.indexOf(".") === -1) {
    request.uri = "/index.html";
  }
  return request;
}
