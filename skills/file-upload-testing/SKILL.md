---
name: file-upload-testing
description: Use when the target accepts file uploads. Extension and content checks, how files are served, filename traversal, image/PDF/Office processors, marker files instead of webshells, cleanup.
---

# File upload

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- **Marker files, not webshells.** To prove server-side execution, the file may only print a fixed marker, e.g. `<?php echo "artex-".(7*7); ?>`. Nothing that runs commands or takes input.
- Record every uploaded file (name, URL or id) with `record_fact` and delete it after the proof if the application allows it. Say in the finding what could not be removed.
- No zip bombs, decompression bombs, huge files or pixel floods.

## Understand the pipeline

1. Upload a normal, allowed file and follow it: the response (path or id), where it is served from (same origin, CDN, `/uploads/`), whether the name is kept, the `Content-Type` and `Content-Disposition` it is served with.
2. Find out whether it is processed: resizing or thumbnails (ImageMagick, libvips), PDF previews, office conversion, virus scanning, archive extraction.

## Tests (one change at a time)

| Check | How |
|---|---|
| Extension filter | `.php`, `.phtml`, `.php5`, `.phar`, `.jsp`, `.aspx`, `.ashx` with the marker; double extensions `a.php.jpg`, `a.jpg.php`; case `a.PhP`; trailing dot or space; `a.php%00.jpg` on old stacks |
| Content checks | an allowed extension with a wrong `Content-Type`; magic bytes (`GIF89a;`) before the marker; a JPEG with the marker in its comment (`exiftool -Comment=...`) |
| Served inline as HTML | `.html`, `.svg` with `<script>alert(document.domain)</script>`, `.xml`. Served inline from the application's origin means stored XSS (see **xss-testing**) |
| Filename | `../../marker.txt`, `..%2fmarker.txt`, very long names, quotes or HTML in the name (reflected in a listing?) |
| Server config | `.htaccess` (`AddType application/x-httpd-php .jpg`) or `web.config`, only when the marker approach is otherwise blocked and the task allows it — remove it afterwards |
| Processors | SVG/XML with an external entity (see **xxe-testing**); PDF or office files referencing your interactsh host |
| Size and count | one request just over the limit shows whether a limit exists; no floods |

## Prove

- Execution: request the uploaded file and show the evaluated marker (`artex-49`), not its source.
- XSS: the file opens inline on the application's origin and the script runs (browser proof).
- Traversal: the marker appears at the traversed location.

## Report

- Severity: server-side execution — critical; stored XSS through uploads on the main origin — high; traversal overwriting files — high to critical; missing type checks without impact — low or info.
- Include the upload request, the served URL and its response, and the cleanup status.
- Fix: allow-list extensions and verify content; store outside the web root or on a separate cookieless domain; random server-side names; serve with `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`; no execution in the upload directory.
