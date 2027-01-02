// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'closure_audit.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ClosureAudit _$ClosureAuditFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items'],
  );
  return ClosureAudit(
    items: (json['items'] as List<dynamic>)
        .map((e) => ClosureEvent.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$ClosureAuditToJson(ClosureAudit instance) =>
    <String, dynamic>{'items': instance.items.map((e) => e.toJson()).toList()};
