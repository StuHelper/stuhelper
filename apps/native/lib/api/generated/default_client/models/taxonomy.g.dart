// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'taxonomy.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Taxonomy _$TaxonomyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'created_at',
      'id',
      'name',
      'revision',
      'sort_order',
      'status',
      'updated_at',
    ],
    requiredKeys: const [
      'created_at',
      'id',
      'name',
      'revision',
      'sort_order',
      'status',
      'updated_at',
    ],
    disallowNullValues: const [
      'created_at',
      'id',
      'name',
      'revision',
      'sort_order',
      'status',
      'updated_at',
    ],
  );
  return Taxonomy(
    createdAt: Taxonomy._read_createdAt(json['created_at']),
    id: json['id'] as String,
    name: json['name'] as String,
    revision: Taxonomy._read_revision(json['revision']),
    sortOrder: Taxonomy._read_sortOrder(json['sort_order']),
    status: json['status'] as String,
    updatedAt: Taxonomy._read_updatedAt(json['updated_at']),
  );
}

Map<String, dynamic> _$TaxonomyToJson(Taxonomy instance) => <String, dynamic>{
  'created_at': ?Taxonomy._write_createdAt(instance.createdAt),
  'id': instance.id,
  'name': instance.name,
  'revision': ?Taxonomy._write_revision(instance.revision),
  'sort_order': ?Taxonomy._write_sortOrder(instance.sortOrder),
  'status': instance.status,
  'updated_at': ?Taxonomy._write_updatedAt(instance.updatedAt),
};
