// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_user_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminUserItem _$AdminUserItemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'active_session_count',
      'avatar_review_state',
      'closure_effective_at',
      'closure_requested_at',
      'created_at',
      'display_name',
      'display_name_review_state',
      'id',
      'preferred_school',
      'role_codes',
      'status',
      'updated_at',
      'username',
    ],
    requiredKeys: const [
      'active_session_count',
      'avatar_review_state',
      'created_at',
      'display_name',
      'display_name_review_state',
      'id',
      'preferred_school',
      'role_codes',
      'status',
      'updated_at',
      'username',
    ],
    disallowNullValues: const [
      'active_session_count',
      'avatar_review_state',
      'closure_effective_at',
      'closure_requested_at',
      'created_at',
      'display_name',
      'display_name_review_state',
      'id',
      'preferred_school',
      'role_codes',
      'status',
      'updated_at',
      'username',
    ],
  );
  return AdminUserItem(
    activeSessionCount: AdminUserItem._read_activeSessionCount(
      json['active_session_count'],
    ),
    avatarReviewState: json['avatar_review_state'] as String,
    closureEffectiveAt: AdminUserItem._read_closureEffectiveAt(
      json['closure_effective_at'],
    ),
    closureRequestedAt: AdminUserItem._read_closureRequestedAt(
      json['closure_requested_at'],
    ),
    createdAt: AdminUserItem._read_createdAt(json['created_at']),
    displayName: json['display_name'] as String,
    displayNameReviewState: json['display_name_review_state'] as String,
    id: json['id'] as String,
    preferredSchool: json['preferred_school'] as String,
    roleCodes: (json['role_codes'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    status: AdminUserItem._read_status(json['status']),
    updatedAt: AdminUserItem._read_updatedAt(json['updated_at']),
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$AdminUserItemToJson(AdminUserItem instance) =>
    <String, dynamic>{
      'active_session_count': ?AdminUserItem._write_activeSessionCount(
        instance.activeSessionCount,
      ),
      'avatar_review_state': instance.avatarReviewState,
      'closure_effective_at': ?AdminUserItem._write_closureEffectiveAt(
        instance.closureEffectiveAt,
      ),
      'closure_requested_at': ?AdminUserItem._write_closureRequestedAt(
        instance.closureRequestedAt,
      ),
      'created_at': ?AdminUserItem._write_createdAt(instance.createdAt),
      'display_name': instance.displayName,
      'display_name_review_state': instance.displayNameReviewState,
      'id': instance.id,
      'preferred_school': instance.preferredSchool,
      'role_codes': instance.roleCodes,
      'status': ?AdminUserItem._write_status(instance.status),
      'updated_at': ?AdminUserItem._write_updatedAt(instance.updatedAt),
      'username': instance.username,
    };
