// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_app_scopes_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminAppScopesBody _$AdminAppScopesBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['allowed_scopes', 'expected_revision', 'reason'],
    requiredKeys: const ['allowed_scopes', 'expected_revision'],
    disallowNullValues: const ['expected_revision', 'reason'],
  );
  return AdminAppScopesBody(
    allowedScopes: (json['allowed_scopes'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    expectedRevision: AdminAppScopesBody._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$AdminAppScopesBodyToJson(AdminAppScopesBody instance) =>
    <String, dynamic>{
      'allowed_scopes': instance.allowedScopes,
      'expected_revision': ?AdminAppScopesBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'reason': ?instance.reason,
    };
