// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'tax_write_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TaxWriteBody _$TaxWriteBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'course_id',
      'fields_schema',
      'group_by_field',
      'id',
      'names',
      'parent_id',
      'reason',
      'revision',
      'slug',
      'sort_order',
      'status',
    ],
    requiredKeys: const ['names', 'status'],
    disallowNullValues: const [
      'course_id',
      'group_by_field',
      'id',
      'names',
      'parent_id',
      'reason',
      'revision',
      'slug',
      'sort_order',
      'status',
    ],
  );
  return TaxWriteBody(
    courseId: json['course_id'] as String?,
    fieldsSchema: (json['fields_schema'] as List<dynamic>?)
        ?.map((e) => AttributeField.fromJson(e as Map<String, dynamic>))
        .toList(),
    groupByField: json['group_by_field'] as String?,
    id: json['id'] as String?,
    names: Map<String, String>.from(json['names'] as Map),
    parentId: json['parent_id'] as String?,
    reason: json['reason'] as String?,
    revision: TaxWriteBody._read_revision(json['revision']),
    slug: json['slug'] as String?,
    sortOrder: TaxWriteBody._read_sortOrder(json['sort_order']),
    status: TaxWriteBody._read_status(json['status']),
  );
}

Map<String, dynamic> _$TaxWriteBodyToJson(TaxWriteBody instance) =>
    <String, dynamic>{
      'course_id': ?instance.courseId,
      'fields_schema': ?instance.fieldsSchema?.map((e) => e.toJson()).toList(),
      'group_by_field': ?instance.groupByField,
      'id': ?instance.id,
      'names': instance.names,
      'parent_id': ?instance.parentId,
      'reason': ?instance.reason,
      'revision': ?TaxWriteBody._write_revision(instance.revision),
      'slug': ?instance.slug,
      'sort_order': ?TaxWriteBody._write_sortOrder(instance.sortOrder),
      'status': ?TaxWriteBody._write_status(instance.status),
    };
