function formatTimestamp(locale, raw) {
  if (!raw) return ""
  var dt = new Date(raw)
  if (isNaN(dt.getTime())) return String(raw)
  return dt.toLocaleString(locale, Locale.ShortFormat)
}

function vmDisplayFor(item) {
  if (!item) return ""
  return item.vmDisplayName || item.vmName || ""
}

function vmIdFor(item) {
  if (!item) return ""
  return item.vmName || ""
}
