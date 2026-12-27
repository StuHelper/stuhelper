// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'update_section_input_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UpdateSectionInputBody _$UpdateSectionInputBodyFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'expected_section_revision',
      'names',
      'nav_group',
      'reason',
      'sort_order',
      'status',
    ],
    requiredKeys: const ['expected_section_revision'],
    disallowNullValues: const [
      'expected_section_revision',
      'names',
      'nav_group',
      'reason',
      'sort_order',
      'status',
    ],
  );
  return UpdateSectionInputBody(
    expectedSectionRevision:
        UpdateSectionInputBody._read_expectedSectionRevision(
          json['expected_section_revision'],
        ),
    names: (json['names'] as Map<String, dynamic>?)?.map(
      (k, e) => MapEntry(k, e as String),
    ),
    navGroup: json['nav_group'] as String?,
    reason: json['reason'] as String?,
    sortOrder: UpdateSectionInputBody._read_sortOrder(json['sort_order']),
    status: UpdateSectionInputBody._read_status(json['status']),
  );
}

Map<String, dynamic> _$UpdateSectionInputBodyToJson(
  UpdateSectionInputBody instance,
) => <String, dynamic>{
  'expected_section_revision':
      ?UpdateSectionInputBody._write_expectedSectionRevision(
        instance.expectedSectionRevision,
      ),
  'names': ?instance.names,
  'nav_group': ?instance.navGroup,
  'reason': ?instance.reason,
  'sort_order': ?UpdateSectionInputBody._write_sortOrder(instance.sortOrder),
  'status': ?UpdateSectionInputBody._write_status(instance.status),
};
