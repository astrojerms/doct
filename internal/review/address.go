package review

// Recognize address boundaries, not DNS validity. Domains may contain Unicode
// letters, numbers and combining marks even though doct handles are ASCII.
const addressDomain = `(?:[\p{L}\p{N}_][\p{L}\p{N}\p{M}_.-]*|\[[^\[\]\r\n]+\])`
