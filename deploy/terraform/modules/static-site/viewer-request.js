// CloudFront Function on the web app's requests (not /api/*, which goes
// straight to API Gateway). The app is one page: a path without a file
// extension, like /projects/123, gets index.html, and the app routes it.
// Doing it here rather than with error pages keeps real 404s for files.
function handler(event) {
  var request = event.request;
  var last = request.uri.split("/").pop();
  if (last.indexOf(".") === -1) {
    request.uri = "/index.html";
  }
  return request;
}
