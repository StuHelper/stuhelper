// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_governance_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiGovernanceResult _$WikiGovernanceResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'checked_from_revision_id',
      'impact',
      'revision',
      'revision_id',
    ],
    requiredKeys: const ['revision'],
    disallowNullValues: const [
      'checked_from_revision_id',
      'impact',
      'revision',
      'revision_id',
    ],
  );
  return WikiGovernanceResult(
    checkedFromRevisionId: json['checked_from_revision_id'] as String?,
    impact: json['impact'] == null
        ? null
        : WikiImpact.fromJson(json['impact'] as Map<String, dynamic>),
    revision: WikiGovernanceResult._read_revision(json['revision']),
    revisionId: json['revision_id'] as String?,
  );
}

Map<String, dynamic> _$WikiGovernanceResultToJson(
  WikiGovernanceResult instance,
) => <String, dynamic>{
  'checked_from_revision_id': ?instance.checkedFromRevisionId,
  'impact': ?instance.impact?.toJson(),
  'revision': ?WikiGovernanceResult._write_revision(instance.revision),
  'revision_id': ?instance.revisionId,
};
