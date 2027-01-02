// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'directory_state.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DirectoryState _$DirectoryStateFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'active_edition_id',
      'current',
      'policy',
      'policy_revision',
      'previous_edition_id',
      'prior',
    ],
    requiredKeys: const [
      'active_edition_id',
      'current',
      'policy',
      'policy_revision',
      'previous_edition_id',
      'prior',
    ],
    disallowNullValues: const [
      'active_edition_id',
      'current',
      'policy',
      'policy_revision',
      'previous_edition_id',
      'prior',
    ],
  );
  return DirectoryState(
    activeEditionId: DirectoryState._read_activeEditionId(
      json['active_edition_id'],
    ),
    current: DirectorySummary.fromJson(json['current'] as Map<String, dynamic>),
    policy: DirectoryPolicy.fromJson(json['policy'] as Map<String, dynamic>),
    policyRevision: DirectoryState._read_policyRevision(
      json['policy_revision'],
    ),
    previousEditionId: DirectoryState._read_previousEditionId(
      json['previous_edition_id'],
    ),
    prior: DirectorySummary.fromJson(json['prior'] as Map<String, dynamic>),
  );
}

Map<String, dynamic> _$DirectoryStateToJson(DirectoryState instance) =>
    <String, dynamic>{
      'active_edition_id': ?DirectoryState._write_activeEditionId(
        instance.activeEditionId,
      ),
      'current': instance.current.toJson(),
      'policy': instance.policy.toJson(),
      'policy_revision': ?DirectoryState._write_policyRevision(
        instance.policyRevision,
      ),
      'previous_edition_id': ?DirectoryState._write_previousEditionId(
        instance.previousEditionId,
      ),
      'prior': instance.prior.toJson(),
    };
