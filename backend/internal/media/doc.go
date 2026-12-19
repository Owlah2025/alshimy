// Package media owns media bytes and the byte-processing lifecycle.
//
// Media owns upload objects, immutable object versions, malware-scan evidence,
// transcoding evidence, and HLS rendition outputs. It deliberately does not
// own series, lesson, answer or publication metadata; those boundaries remain
// in their owning packages. Callers pass an opaque owner reference (owner_kind,
// owner_id) when a media operation needs to bind bytes to a higher-level
// record, but media does not import or decide higher-level behavior.
package media
