// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiPage _$WikiPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'ai_hold',
      'breadcrumbs',
      'campus',
      'id',
      'images',
      'nodes',
      'parent_id',
      'protection',
      'resolved_links',
      'revision',
      'school',
      'section',
      'short_code',
      'toc',
    ],
    requiredKeys: const [
      'ai_hold',
      'breadcrumbs',
      'campus',
      'id',
      'images',
      'nodes',
      'protection',
      'resolved_links',
      'revision',
      'school',
      'section',
      'short_code',
      'toc',
    ],
    disallowNullValues: const [
      'ai_hold',
      'breadcrumbs',
      'campus',
      'id',
      'images',
      'nodes',
      'parent_id',
      'protection',
      'resolved_links',
      'revision',
      'school',
      'section',
      'short_code',
      'toc',
    ],
  );
  return WikiPage(
    aiHold: json['ai_hold'] as bool,
    breadcrumbs: (json['breadcrumbs'] as List<dynamic>)
        .map((e) => WikiReference.fromJson(e as Map<String, dynamic>))
        .toList(),
    campus: json['campus'] as String,
    id: json['id'] as String,
    images: (json['images'] as List<dynamic>)
        .map((e) => WikiImage.fromJson(e as Map<String, dynamic>))
        .toList(),
    nodes: (json['nodes'] as List<dynamic>)
        .map((e) => WikiNode.fromJson(e as Map<String, dynamic>))
        .toList(),
    parentId: json['parent_id'] as String?,
    protection: json['protection'] as String,
    resolvedLinks: (json['resolved_links'] as List<dynamic>)
        .map((e) => WikiResolvedLink.fromJson(e as Map<String, dynamic>))
        .toList(),
    revision: WikiRevision.fromJson(json['revision'] as Map<String, dynamic>),
    school: json['school'] as String,
    section: WikiSection.fromJson(json['section'] as Map<String, dynamic>),
    shortCode: json['short_code'] as String,
    toc: (json['toc'] as List<dynamic>)
        .map((e) => WikiHeading.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiPageToJson(WikiPage instance) => <String, dynamic>{
  'ai_hold': instance.aiHold,
  'breadcrumbs': instance.breadcrumbs.map((e) => e.toJson()).toList(),
  'campus': instance.campus,
  'id': instance.id,
  'images': instance.images.map((e) => e.toJson()).toList(),
  'nodes': instance.nodes.map((e) => e.toJson()).toList(),
  'parent_id': ?instance.parentId,
  'protection': instance.protection,
  'resolved_links': instance.resolvedLinks.map((e) => e.toJson()).toList(),
  'revision': instance.revision.toJson(),
  'school': instance.school,
  'section': instance.section.toJson(),
  'short_code': instance.shortCode,
  'toc': instance.toc.map((e) => e.toJson()).toList(),
};
