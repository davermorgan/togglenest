// CloudFront Function on every request to the public site (ADR 0017):
//
//   www.togglenest.com/faqs/  goes to togglenest.com/faqs/
//   /faqs                     goes to /faqs/, the address pages link to
//   /faqs/                    gets the file /faqs/index.html
//
// Tested in apps/site/test/viewer-request.test.ts.
function handler(event) {
  var request = event.request;
  var asked = request.headers.host.value;
  var host = asked.replace(/^www\./, "");
  var uri = request.uri;
  var last = uri.split("/").pop();
  if (last !== "" && last.indexOf(".") === -1) {
    uri += "/";
  }
  if (host !== asked || uri !== request.uri) {
    return {
      statusCode: 301,
      statusDescription: "Moved Permanently",
      // With the host, so a path like //example.com can't lead elsewhere.
      headers: { location: { value: "https://" + host + uri } },
    };
  }
  if (last === "") {
    request.uri += "index.html";
  }
  return request;
}
