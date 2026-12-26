// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_placement.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiPlacement _$WikiPlacementFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus_id',
      'id',
      'parent_id',
      'revision',
      'section_id',
      'sort_order',
      'state',
      'visible_descendants',
      'visible_direct_children',
    ],
    requiredKeys: const [
      'id',
      'revision',
      'section_id',
      'sort_order',
      'state',
      'visible_descendants',
      'visible_direct_children',
    ],
    disallowNullValues: const [
      'campus_id',
      'id',
      'parent_id',
      'revision',
      'section_id',
      'sort_order',
      'state',
      'visible_descendants',
      'visible_direct_children',
    ],
  );
  return WikiPlacement(
    campusId: json['campus_id'] as String?,
    id: json['id'] as String,
    parentId: json['parent_id'] as String?,
    revision: WikiPlacement._read_revision(json['revision']),
    sectionId: json['section_id'] as String,
    sortOrder: WikiPlacement._read_sortOrder(json['sort_order']),
    state: json['state'] as String,
    visibleDescendants: WikiPlacement._read_visibleDescendants(
      json['visible_descendants'],
    ),
    visibleDirectChildren: WikiPlacement._read_visibleDirectChildren(
      json['visible_direct_children'],
    ),
  );
}

Map<String, dynamic> _$WikiPlacementToJson(WikiPlacement instance) =>
    <String, dynamic>{
      'campus_id': ?instance.campusId,
      'id': instance.id,
      'parent_id': ?instance.parentId,
      'revision': ?WikiPlacement._write_revision(instance.revision),
      'section_id': instance.sectionId,
      'sort_order': ?WikiPlacement._write_sortOrder(instance.sortOrder),
      'state': instance.state,
      'visible_descendants': ?WikiPlacement._write_visibleDescendants(
        instance.visibleDescendants,
      ),
      'visible_direct_children': ?WikiPlacement._write_visibleDirectChildren(
        instance.visibleDirectChildren,
      ),
    };
