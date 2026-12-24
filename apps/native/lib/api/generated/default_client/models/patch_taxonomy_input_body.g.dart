// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'patch_taxonomy_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PatchTaxonomyInputBody _$PatchTaxonomyInputBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['name', 'reason', 'revision', 'sort_order', 'status'],
    requiredKeys: const ['revision'],
    disallowNullValues: const [
      'name',
      'reason',
      'revision',
      'sort_order',
      'status',
    ],
  );
  return PatchTaxonomyInputBody(
    name: json['name'] as String?,
    reason: json['reason'] as String?,
    revision: PatchTaxonomyInputBody._read_revision(json['revision']),
    sortOrder: PatchTaxonomyInputBody._read_sortOrder(json['sort_order']),
    status: PatchTaxonomyInputBody._read_status(json['status']),
  );
}

Map<String, dynamic> _$PatchTaxonomyInputBodyToJson(
  PatchTaxonomyInputBody instance,
) => <String, dynamic>{
  'name': ?instance.name,
  'reason': ?instance.reason,
  'revision': ?PatchTaxonomyInputBody._write_revision(instance.revision),
  'sort_order': ?PatchTaxonomyInputBody._write_sortOrder(instance.sortOrder),
  'status': ?PatchTaxonomyInputBody._write_status(instance.status),
};
