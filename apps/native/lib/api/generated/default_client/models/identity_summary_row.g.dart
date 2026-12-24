// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'identity_summary_row.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

IdentitySummaryRow _$IdentitySummaryRowFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['display_name', 'id', 'issuers', 'status', 'username'],
    requiredKeys: const ['display_name', 'id', 'issuers', 'status', 'username'],
    disallowNullValues: const ['display_name', 'id', 'status', 'username'],
  );
  return IdentitySummaryRow(
    displayName: json['display_name'] as String,
    id: json['id'] as String,
    issuers: (json['issuers'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    status: json['status'] as String,
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$IdentitySummaryRowToJson(IdentitySummaryRow instance) =>
    <String, dynamic>{
      'display_name': instance.displayName,
      'id': instance.id,
      'issuers': instance.issuers,
      'status': instance.status,
      'username': instance.username,
    };
