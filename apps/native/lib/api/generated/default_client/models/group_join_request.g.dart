// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'group_join_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GroupJoinRequest _$GroupJoinRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'applicant_id',
      'avatar_url',
      'created_at',
      'display_name',
      'id',
      'message',
      'review_note',
      'state',
      'updated_at',
      'username',
    ],
    requiredKeys: const [
      'applicant_id',
      'avatar_url',
      'created_at',
      'display_name',
      'id',
      'message',
      'state',
      'updated_at',
      'username',
    ],
    disallowNullValues: const [
      'applicant_id',
      'avatar_url',
      'created_at',
      'display_name',
      'id',
      'message',
      'review_note',
      'state',
      'updated_at',
      'username',
    ],
  );
  return GroupJoinRequest(
    applicantId: json['applicant_id'] as String,
    avatarUrl: json['avatar_url'] as String,
    createdAt: GroupJoinRequest._read_createdAt(json['created_at']),
    displayName: json['display_name'] as String,
    id: json['id'] as String,
    message: json['message'] as String,
    reviewNote: json['review_note'] as String?,
    state: GroupJoinRequest._read_state(json['state']),
    updatedAt: GroupJoinRequest._read_updatedAt(json['updated_at']),
    username: json['username'] as String,
  );
}

Map<String, dynamic> _$GroupJoinRequestToJson(GroupJoinRequest instance) =>
    <String, dynamic>{
      'applicant_id': instance.applicantId,
      'avatar_url': instance.avatarUrl,
      'created_at': ?GroupJoinRequest._write_createdAt(instance.createdAt),
      'display_name': instance.displayName,
      'id': instance.id,
      'message': instance.message,
      'review_note': ?instance.reviewNote,
      'state': ?GroupJoinRequest._write_state(instance.state),
      'updated_at': ?GroupJoinRequest._write_updatedAt(instance.updatedAt),
      'username': instance.username,
    };
