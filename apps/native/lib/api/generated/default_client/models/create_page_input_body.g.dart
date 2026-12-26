// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_page_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreatePageInputBody _$CreatePageInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus_id',
      'markdown',
      'parent_id',
      'section_id',
      'slug',
      'summary',
      'title',
    ],
    requiredKeys: const ['section_id'],
    disallowNullValues: const [
      'campus_id',
      'markdown',
      'parent_id',
      'section_id',
      'slug',
      'summary',
      'title',
    ],
  );
  return CreatePageInputBody(
    campusId: json['campus_id'] as String?,
    markdown: json['markdown'] as String?,
    parentId: json['parent_id'] as String?,
    sectionId: json['section_id'] as String,
    slug: json['slug'] as String?,
    summary: json['summary'] as String?,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$CreatePageInputBodyToJson(
  CreatePageInputBody instance,
) => <String, dynamic>{
  'campus_id': ?instance.campusId,
  'markdown': ?instance.markdown,
  'parent_id': ?instance.parentId,
  'section_id': instance.sectionId,
  'slug': ?instance.slug,
  'summary': ?instance.summary,
  'title': ?instance.title,
};
