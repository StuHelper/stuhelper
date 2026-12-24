// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'create_taxonomy.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CreateTaxonomy _$CreateTaxonomyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['kind', 'name', 'reason', 'sort_order', 'status'],
    requiredKeys: const ['kind', 'name'],
    disallowNullValues: const [
      'kind',
      'name',
      'reason',
      'sort_order',
      'status',
    ],
  );
  return CreateTaxonomy(
    kind: CreateTaxonomy._read_kind(json['kind']),
    name: json['name'] as String,
    reason: json['reason'] as String?,
    sortOrder: CreateTaxonomy._read_sortOrder(json['sort_order']),
    status: CreateTaxonomy._presentValue(json, 'status') == null
        ? CreateTaxonomyStatus.active
        : CreateTaxonomy._read_status(
            CreateTaxonomy._presentValue(json, 'status') as Object,
          ),
  );
}

Map<String, dynamic> _$CreateTaxonomyToJson(CreateTaxonomy instance) =>
    <String, dynamic>{
      'kind': ?CreateTaxonomy._write_kind(instance.kind),
      'name': instance.name,
      'reason': ?instance.reason,
      'sort_order': ?CreateTaxonomy._write_sortOrder(instance.sortOrder),
      'status': ?CreateTaxonomy._write_status(instance.status),
    };
