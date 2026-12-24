// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'audit_entry.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AuditEntry _$AuditEntryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'action',
      'actor_id',
      'after_value',
      'before_value',
      'campus',
      'created_at',
      'group_id',
      'id',
      'module',
      'reason',
      'school',
      'target_id',
      'target_type',
    ],
    requiredKeys: const [
      'action',
      'actor_id',
      'after_value',
      'before_value',
      'created_at',
      'id',
      'reason',
      'target_id',
      'target_type',
    ],
    disallowNullValues: const [
      'action',
      'actor_id',
      'campus',
      'created_at',
      'group_id',
      'id',
      'module',
      'reason',
      'school',
      'target_id',
      'target_type',
    ],
  );
  return AuditEntry(
    action: json['action'] as String,
    actorId: json['actor_id'] as String,
    afterValue: json['after_value'],
    beforeValue: json['before_value'],
    campus: AuditEntry._presentValue(json, 'campus') == null
        ? "*"
        : AuditEntry._read_campus(
            AuditEntry._presentValue(json, 'campus') as Object,
          ),
    createdAt: AuditEntry._read_createdAt(json['created_at']),
    groupId: AuditEntry._presentValue(json, 'group_id') == null
        ? "*"
        : AuditEntry._read_groupId(
            AuditEntry._presentValue(json, 'group_id') as Object,
          ),
    id: json['id'] as String,
    module: AuditEntry._presentValue(json, 'module') == null
        ? "*"
        : AuditEntry._read_module(
            AuditEntry._presentValue(json, 'module') as Object,
          ),
    reason: json['reason'] as String,
    school: AuditEntry._presentValue(json, 'school') == null
        ? "*"
        : AuditEntry._read_school(
            AuditEntry._presentValue(json, 'school') as Object,
          ),
    targetId: json['target_id'] as String,
    targetType: json['target_type'] as String,
  );
}

Map<String, dynamic> _$AuditEntryToJson(AuditEntry instance) =>
    <String, dynamic>{
      'action': instance.action,
      'actor_id': instance.actorId,
      'after_value': instance.afterValue,
      'before_value': instance.beforeValue,
      'campus': ?AuditEntry._write_campus(instance.campus),
      'created_at': ?AuditEntry._write_createdAt(instance.createdAt),
      'group_id': ?AuditEntry._write_groupId(instance.groupId),
      'id': instance.id,
      'module': ?AuditEntry._write_module(instance.module),
      'reason': instance.reason,
      'school': ?AuditEntry._write_school(instance.school),
      'target_id': instance.targetId,
      'target_type': instance.targetType,
    };
