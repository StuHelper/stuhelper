// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'kind_spec.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

KindSpec _$KindSpecFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'actions',
      'batch_actions',
      'kind',
      'module',
      'proposal_mode',
      'quick_approve',
      'quick_hide',
      'quick_reject',
    ],
    requiredKeys: const [
      'actions',
      'batch_actions',
      'kind',
      'module',
      'proposal_mode',
      'quick_approve',
      'quick_hide',
      'quick_reject',
    ],
    disallowNullValues: const [
      'actions',
      'batch_actions',
      'kind',
      'module',
      'proposal_mode',
      'quick_approve',
      'quick_hide',
      'quick_reject',
    ],
  );
  return KindSpec(
    actions: (json['actions'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    batchActions: (json['batch_actions'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    kind: json['kind'] as String,
    module: json['module'] as String,
    proposalMode: KindSpec._read_proposalMode(json['proposal_mode']),
    quickApprove: json['quick_approve'] as String,
    quickHide: json['quick_hide'] as String,
    quickReject: json['quick_reject'] as String,
  );
}

Map<String, dynamic> _$KindSpecToJson(KindSpec instance) => <String, dynamic>{
  'actions': instance.actions,
  'batch_actions': instance.batchActions,
  'kind': instance.kind,
  'module': instance.module,
  'proposal_mode': ?KindSpec._write_proposalMode(instance.proposalMode),
  'quick_approve': instance.quickApprove,
  'quick_hide': instance.quickHide,
  'quick_reject': instance.quickReject,
};
