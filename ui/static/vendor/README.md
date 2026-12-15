Vendored from the official npm packages; served at /static/vendor/, never from a CDN.

| File | Package | Version | npm integrity | License |
|---|---|---|---|---|
| htmx-2.0.11.min.js | htmx.org (dist/htmx.min.js) | 2.0.11 | sha512-Thx/WtpeOQqSrqBCw/A1cwGJGg4UrVa3+sW0GmrM3p4gJgO89ecH4qtbnyzDDWFvBTqjnIMCgELTNt636dtamA== | Zero-Clause BSD |
| htmx-ext-sse-2.2.4.js | htmx-ext-sse (sse.js) | 2.2.4 | sha512-LJmxVhykyflBWgh5PvbRidcyuqMHlgfajmmzumvKctv9puvsufeH6OaejSMZTNTnEI8O2wXXn4ZZtBdpEMqmEQ== | Zero-Clause BSD |
| hls.light-1.7.5.min.js | hls.js (dist/hls.light.min.js) | 1.7.5 | sha512-QeE7+eC4fQ5LoeUbfg86tf6M5Nr9LMPMtRCRN42SsKM7AAKGjNULFFlWfKlNZDtBbFBmwQ8VM/pKIcx7TvNE5g== | Apache-2.0 |

sha256 of the files as vendored:

```
d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717  htmx-2.0.11.min.js
3b5992a541619babefc4c169505af474df5c3039da51e59b96ccf9241ecd61d2  htmx-ext-sse-2.2.4.js
f7e2119b620b9e46b765e9fb85c4ef8a6295b07cf29b87907425103d76518a7f  hls.light-1.7.5.min.js
```

To update: `npm pack htmx.org@<v> htmx-ext-sse@<v>`, check the integrity against `npm view`, copy the same two files, rename with the new version and update the template's script tags and this table.

hls.js is loaded by boldly.js only when a video's HLS stream can't be played by the browser itself (desktop Firefox); update its file name there too.
