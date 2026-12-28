final shortCodePattern = RegExp(r'^[1-9]\d{9}$');
final schoolSlugPattern = RegExp(r'^[a-z0-9][a-z0-9-]{1,47}$');
const _uuid = r'^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$';
final uuidPattern = RegExp(_uuid, caseSensitive: false);
final canonicalUuidPattern = RegExp(_uuid);
final legalVersionPattern = RegExp(r'^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$');
final digestPattern = RegExp(r'^[0-9a-f]{64}$');

// Parse with Dart's URI implementation. Only the public/native authorization
// flow may use the HTTP loopback exception. Never pass a raw link to the OS.
Uri? checkedWebUri(
  String raw, {
  bool allowLoopback = false,
  bool allowFragment = false,
  bool allowHttp = false,
}) {
  if (RegExp(
    r'[\s\\<>\x00-\x1f\x7f-\x9f]|%0[ad]|%(?![a-f0-9]{2})',
    caseSensitive: false,
  ).hasMatch(raw)) {
    return null;
  }
  final uri = Uri.tryParse(raw);
  if (uri == null ||
      uri.host.isEmpty ||
      uri.userInfo.isNotEmpty ||
      !allowFragment && uri.hasFragment ||
      uri.port < 1 ||
      uri.port > 65535) {
    return null;
  }
  final authority = raw.split(RegExp('[/?#]')).elementAtOrNull(2) ?? '';
  if (authority.isEmpty ||
      authority.contains('@') ||
      authority.contains('%') ||
      authority.endsWith(':')) {
    return null;
  }
  if (uri.scheme == 'https' || allowHttp && uri.scheme == 'http') return uri;
  if (!allowLoopback || uri.scheme != 'http') return null;
  if (uri.host == 'localhost' || uri.host == '::1') return uri;
  try {
    final ip = Uri.parseIPv4Address(uri.host);
    if (ip.first == 127 && ip.join('.') == uri.host) return uri;
  } on FormatException {
    return null;
  }
  return null;
}
