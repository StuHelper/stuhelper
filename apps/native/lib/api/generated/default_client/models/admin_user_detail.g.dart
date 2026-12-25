// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_user_detail.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminUserDetail _$AdminUserDetailFromJson(Map<String, dynamic> json) {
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
      'group_count',
      'id',
      'post_count',
      'preferred_locale',
      'preferred_school',
      'resource_count',
      'review_count',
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
      'group_count',
      'id',
      'post_count',
      'preferred_locale',
      'preferred_school',
      'resource_count',
      'review_count',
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
      'group_count',
      'id',
      'post_count',
      'preferred_locale',
      'preferred_school',
      'resource_count',
      'review_count',
      'role_codes',
      'status',
      'updated_at',
      'username',
    ],
  );
  return AdminUserDetail(
    activeSessionCount: AdminUserDetail._read_activeSessionCount(
      json['active_session_count'],
    ),
    avatarReviewState: json['avatar_review_state'] as String,
    closureEffectiveAt: AdminUserDetail._read_closureEffectiveAt(
      json['closure_effective_at'],
    ),
    closureRequestedAt: AdminUserDetail._read_closureRequestedAt(
      json['closure_requested_at'],
    ),
    createdAt: AdminUserDetail._read_createdAt(json['created_at']),
    displayName: json['display_name'] as String,
    displayNameReviewState: json['display_name_review_state'] as String,
    groupCount: AdminUserDetail._read_groupCount(json['group_count']),
    id: json['id'] as String,
    postCount: AdminUserDetail._read_postCount(json['post_count']),
    preferredLocale: json['preferred_locale'] as String,
    preferredSchool: json['preferred_school'] as String,
    resourceCount: AdminUserDetail._read_resourceCount(json['resource_count']),
    reviewCount: AdminUserDetail._read_reviewCount(json['review_count']),
    roleCodes: (json['role_codes'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    status: AdminUserDetail._read_status(json['status']),
    updatedAt: AdminUserDetail._read_updatedAt(json['updated_at']),
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$AdminUserDetailToJson(AdminUserDetail instance) =>
    <String, dynamic>{
      'active_session_count': ?AdminUserDetail._write_activeSessionCount(
        instance.activeSessionCount,
      ),
      'avatar_review_state': instance.avatarReviewState,
      'closure_effective_at': ?AdminUserDetail._write_closureEffectiveAt(
        instance.closureEffectiveAt,
      ),
      'closure_requested_at': ?AdminUserDetail._write_closureRequestedAt(
        instance.closureRequestedAt,
      ),
      'created_at': ?AdminUserDetail._write_createdAt(instance.createdAt),
      'display_name': instance.displayName,
      'display_name_review_state': instance.displayNameReviewState,
      'group_count': ?AdminUserDetail._write_groupCount(instance.groupCount),
      'id': instance.id,
      'post_count': ?AdminUserDetail._write_postCount(instance.postCount),
      'preferred_locale': instance.preferredLocale,
      'preferred_school': instance.preferredSchool,
      'resource_count': ?AdminUserDetail._write_resourceCount(
        instance.resourceCount,
      ),
      'review_count': ?AdminUserDetail._write_reviewCount(instance.reviewCount),
      'role_codes': instance.roleCodes,
      'status': ?AdminUserDetail._write_status(instance.status),
      'updated_at': ?AdminUserDetail._write_updatedAt(instance.updatedAt),
      'username': instance.username,
    };
