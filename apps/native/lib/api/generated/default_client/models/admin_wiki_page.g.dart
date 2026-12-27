// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_wiki_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminWikiPage _$AdminWikiPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'active_revision_id',
      'ai_hold',
      'campus',
      'id',
      'protection',
      'revision',
      'revisions',
      'school',
      'section_id',
      'short_code',
      'state',
      'visible_descendants',
      'visible_direct_children',
    ],
    requiredKeys: const [
      'ai_hold',
      'campus',
      'id',
      'protection',
      'revision',
      'revisions',
      'school',
      'section_id',
      'short_code',
      'state',
      'visible_descendants',
      'visible_direct_children',
    ],
    disallowNullValues: const [
      'active_revision_id',
      'ai_hold',
      'campus',
      'id',
      'protection',
      'revision',
      'revisions',
      'school',
      'section_id',
      'short_code',
      'state',
      'visible_descendants',
      'visible_direct_children',
    ],
  );
  return AdminWikiPage(
    activeRevisionId: json['active_revision_id'] as String?,
    aiHold: json['ai_hold'] as bool,
    campus: json['campus'] as String,
    id: json['id'] as String,
    protection: json['protection'] as String,
    revision: AdminWikiPage._read_revision(json['revision']),
    revisions: (json['revisions'] as List<dynamic>)
        .map((e) => WikiHistoryEntry.fromJson(e as Map<String, dynamic>))
        .toList(),
    school: json['school'] as String,
    sectionId: json['section_id'] as String,
    shortCode: json['short_code'] as String,
    state: json['state'] as String,
    visibleDescendants: AdminWikiPage._read_visibleDescendants(
      json['visible_descendants'],
    ),
    visibleDirectChildren: AdminWikiPage._read_visibleDirectChildren(
      json['visible_direct_children'],
    ),
  );
}

Map<String, dynamic> _$AdminWikiPageToJson(AdminWikiPage instance) =>
    <String, dynamic>{
      'active_revision_id': ?instance.activeRevisionId,
      'ai_hold': instance.aiHold,
      'campus': instance.campus,
      'id': instance.id,
      'protection': instance.protection,
      'revision': ?AdminWikiPage._write_revision(instance.revision),
      'revisions': instance.revisions.map((e) => e.toJson()).toList(),
      'school': instance.school,
      'section_id': instance.sectionId,
      'short_code': instance.shortCode,
      'state': instance.state,
      'visible_descendants': ?AdminWikiPage._write_visibleDescendants(
        instance.visibleDescendants,
      ),
      'visible_direct_children': ?AdminWikiPage._write_visibleDirectChildren(
        instance.visibleDirectChildren,
      ),
    };
