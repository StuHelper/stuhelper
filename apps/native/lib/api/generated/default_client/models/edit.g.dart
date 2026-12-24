// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'edit.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Edit _$EditFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'attributes',
      'category_id',
      'course_id',
      'description',
      'directory_id',
      'media_asset_ids',
      'origin_author',
      'origin_kind',
      'origin_license',
      'origin_source',
      'tags',
      'teacher_id',
      'term_id',
      'title',
    ],
    requiredKeys: const [
      'category_id',
      'course_id',
      'media_asset_ids',
      'origin_kind',
      'title',
    ],
    disallowNullValues: const [
      'attributes',
      'category_id',
      'course_id',
      'description',
      'directory_id',
      'media_asset_ids',
      'origin_author',
      'origin_kind',
      'origin_license',
      'origin_source',
      'teacher_id',
      'term_id',
      'title',
    ],
  );
  return Edit(
    attributes: json['attributes'] as Map<String, dynamic>?,
    categoryId: json['category_id'] as String,
    courseId: json['course_id'] as String,
    description: json['description'] as String?,
    directoryId: json['directory_id'] as String?,
    mediaAssetIds: (json['media_asset_ids'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    originAuthor: json['origin_author'] as String?,
    originKind: Edit._read_originKind(json['origin_kind']),
    originLicense: json['origin_license'] as String?,
    originSource: json['origin_source'] as String?,
    tags: (json['tags'] as List<dynamic>?)?.map((e) => e as String).toList(),
    teacherId: json['teacher_id'] as String?,
    termId: json['term_id'] as String?,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$EditToJson(Edit instance) => <String, dynamic>{
  'attributes': ?instance.attributes,
  'category_id': instance.categoryId,
  'course_id': instance.courseId,
  'description': ?instance.description,
  'directory_id': ?instance.directoryId,
  'media_asset_ids': instance.mediaAssetIds,
  'origin_author': ?instance.originAuthor,
  'origin_kind': ?Edit._write_originKind(instance.originKind),
  'origin_license': ?instance.originLicense,
  'origin_source': ?instance.originSource,
  'tags': ?instance.tags,
  'teacher_id': ?instance.teacherId,
  'term_id': ?instance.termId,
  'title': instance.title,
};
