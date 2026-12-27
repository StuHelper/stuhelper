// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'move_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MoveInputBody _$MoveInputBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'campus_id',
      'expected_page_revision',
      'parent_id',
      'reason',
      'section_id',
      'sort_order',
    ],
    requiredKeys: const ['expected_page_revision', 'section_id', 'sort_order'],
    disallowNullValues: const [
      'campus_id',
      'expected_page_revision',
      'parent_id',
      'reason',
      'section_id',
      'sort_order',
    ],
  );
  return MoveInputBody(
    campusId: json['campus_id'] as String?,
    expectedPageRevision: MoveInputBody._read_expectedPageRevision(
      json['expected_page_revision'],
    ),
    parentId: json['parent_id'] as String?,
    reason: json['reason'] as String?,
    sectionId: json['section_id'] as String,
    sortOrder: MoveInputBody._read_sortOrder(json['sort_order']),
  );
}

Map<String, dynamic> _$MoveInputBodyToJson(MoveInputBody instance) =>
    <String, dynamic>{
      'campus_id': ?instance.campusId,
      'expected_page_revision': ?MoveInputBody._write_expectedPageRevision(
        instance.expectedPageRevision,
      ),
      'parent_id': ?instance.parentId,
      'reason': ?instance.reason,
      'section_id': instance.sectionId,
      'sort_order': ?MoveInputBody._write_sortOrder(instance.sortOrder),
    };
