// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'group_announcement.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GroupAnnouncement _$GroupAnnouncementFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'author_display_name',
      'author_id',
      'author_username',
      'body',
      'created_at',
      'id',
      'pinned',
      'revision',
      'title',
      'updated_at',
    ],
    requiredKeys: const [
      'author_display_name',
      'author_id',
      'author_username',
      'body',
      'created_at',
      'id',
      'pinned',
      'revision',
      'title',
      'updated_at',
    ],
    disallowNullValues: const [
      'author_display_name',
      'author_id',
      'author_username',
      'body',
      'created_at',
      'id',
      'pinned',
      'revision',
      'title',
      'updated_at',
    ],
  );
  return GroupAnnouncement(
    authorDisplayName: json['author_display_name'] as String,
    authorId: json['author_id'] as String,
    authorUsername: json['author_username'] as String,
    body: json['body'] as String,
    createdAt: GroupAnnouncement._read_createdAt(json['created_at']),
    id: json['id'] as String,
    pinned: json['pinned'] as bool,
    revision: GroupAnnouncement._read_revision(json['revision']),
    title: json['title'] as String,
    updatedAt: GroupAnnouncement._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$GroupAnnouncementToJson(GroupAnnouncement instance) =>
    <String, dynamic>{
      'author_display_name': instance.authorDisplayName,
      'author_id': instance.authorId,
      'author_username': instance.authorUsername,
      'body': instance.body,
      'created_at': ?GroupAnnouncement._write_createdAt(instance.createdAt),
      'id': instance.id,
      'pinned': instance.pinned,
      'revision': ?GroupAnnouncement._write_revision(instance.revision),
      'title': instance.title,
      'updated_at': ?GroupAnnouncement._write_updatedAt(instance.updatedAt),
    };
