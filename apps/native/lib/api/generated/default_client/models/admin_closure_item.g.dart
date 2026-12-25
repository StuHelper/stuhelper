// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_closure_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminClosureItem _$AdminClosureItemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'actionable',
      'closure_effective_at',
      'closure_requested_at',
      'display_name',
      'id',
      'status',
      'updated_at',
      'username',
    ],
    requiredKeys: const [
      'actionable',
      'display_name',
      'id',
      'status',
      'updated_at',
      'username',
    ],
    disallowNullValues: const [
      'actionable',
      'closure_effective_at',
      'closure_requested_at',
      'display_name',
      'id',
      'status',
      'updated_at',
      'username',
    ],
  );
  return AdminClosureItem(
    actionable: json['actionable'] as bool,
    closureEffectiveAt: AdminClosureItem._read_closureEffectiveAt(
      json['closure_effective_at'],
    ),
    closureRequestedAt: AdminClosureItem._read_closureRequestedAt(
      json['closure_requested_at'],
    ),
    displayName: json['display_name'] as String,
    id: json['id'] as String,
    status: AdminClosureItem._read_status(json['status']),
    updatedAt: AdminClosureItem._read_updatedAt(json['updated_at']),
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$AdminClosureItemToJson(AdminClosureItem instance) =>
    <String, dynamic>{
      'actionable': instance.actionable,
      'closure_effective_at': ?AdminClosureItem._write_closureEffectiveAt(
        instance.closureEffectiveAt,
      ),
      'closure_requested_at': ?AdminClosureItem._write_closureRequestedAt(
        instance.closureRequestedAt,
      ),
      'display_name': instance.displayName,
      'id': instance.id,
      'status': ?AdminClosureItem._write_status(instance.status),
      'updated_at': ?AdminClosureItem._write_updatedAt(instance.updatedAt),
      'username': instance.username,
    };
