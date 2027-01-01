## Why

Reviewers should see a report's figures without opening untrusted HTML as a website or abandoning inline review on a phone.

## What changes

- Render validated inline SVG as an image, and explicitly granted local PNG, JPEG, or passive SVG in browser reading surfaces and HTML exports.
- Preserve captions and descriptions when a visual is unavailable. Offer fixed layouts for figures, callouts, and columns without applying author CSS.
- Keep the source, exact text anchors, protected review permissions, and Markdown behavior unchanged.

Related: [#151](https://github.com/astrojerms/doct/issues/151). Whole-object review is a separate change.
