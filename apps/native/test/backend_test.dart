import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stuhelper_native/api/generated/api.dart';
import 'package:stuhelper_native/core/api_client.dart';
import 'package:stuhelper_native/core/session_controller.dart';
import 'package:stuhelper_native/l10n/localizations.dart';
import 'package:stuhelper_native/api/binary.gen.dart';
import 'package:stuhelper_native/platform/file_bridge.dart';

import 'fixture.dart';

// Simulate only the system browser. Follow real redirects from the local
// issuer and carry its state cookie back to Go, never to the other origin.
Future<Uri> authorize(Uri login) async {
  final browser = HttpClient();
  final cookies = <Cookie>[];
  try {
    var url = login;
    for (var i = 0; i < 3; i++) {
      expect(url.host, '127.0.0.1');
      final request = await browser.getUrl(url);
      request.followRedirects = false;
      if (url.origin == login.origin) request.cookies.addAll(cookies);
      final response = await request.close();
      await response.drain<void>();
      expect(response.statusCode, inInclusiveRange(300, 399));
      if (url.origin == login.origin) cookies.addAll(response.cookies);
      url = Uri.parse(response.headers.value('location')!);
    }
    expect(url.queryParameters.keys, unorderedEquals(['code', 'state']));
    return url;
  } finally {
    browser.close(force: true);
  }
}

class _Documents extends TemporaryFiles {
  final bytes = <int>[];

  @override
  Future<void> open(
    Stream<Uint8List> stream,
    String mime, {
    required DeliveryPurpose purpose,
    required UserExport userAction,
  }) async {
    expect(purpose, DeliveryPurpose.explicitExport);
    expect(userAction.available, isTrue);
    await for (final chunk in stream) {
      bytes.addAll(chunk);
    }
  }
}

// Exercise a newly created page even when the school has no published entries.
Future<void> checkDraft(
  SessionController phone,
  SessionController admin,
) async {
  final section = await admin.api.createAdminWikiSection(
    school: 'east',
    idempotencyKey: nonce(),
    body: const CreateSectionInputBody(
      slug: 'mobile',
      names: {'zh-CN': 'Mobile'},
      reason: 'Mobile integration',
    ),
  );
  final created = await phone.api.createSchoolWikiPage(
    school: 'east',
    idempotencyKey: nonce(),
    body: CreatePageInputBody(sectionId: section.id, title: 'New article'),
  );
  final code = created.page.shortCode;
  final draft = created.draft;
  final edit = SaveDraftInputBody(
    expectedDraftRevision: draft.revision,
    title: 'Mobile integration example',
    markdown: 'A private draft',
    summary: 'Update the introduction',
  );
  final saved = await phone.api.saveMyWikiDraft(
    school: 'east',
    id: draft.id,
    body: edit,
  );
  expect(saved.revision, greaterThan(draft.revision));
  await expectLater(
    phone.api.saveMyWikiDraft(school: 'east', id: draft.id, body: edit),
    throwsA(predicate<Object>((error) => statusOf(error) == 409)),
  );
  final receipt = NoStoreReceipt();
  final work = await phone.api.getMyWikiWorkspace(
    school: 'east',
    extra: receipt.extra,
  );
  expect(work.items.map((w) => w.draftId), contains(draft.id));
  final otherWork = await admin.api.getMyWikiWorkspace(school: 'east');
  expect(otherWork.items.map((w) => w.draftId), isNot(contains(draft.id)));
  final context = await phone.api.getSchoolWikiEditContext(
    school: 'east',
    shortCode: code,
  );
  expect(context.draft?.markdown, edit.markdown);
  final listed = work.items.singleWhere((item) => item.draftId == draft.id);
  expect(listed.draftRevision, saved.revision);
  Future<void> remove(int revision) => phone.api.deleteMyWikiDraft(
    school: 'east',
    id: draft.id,
    body: DeleteDraftInputBody(expectedDraftRevision: revision),
  );
  await expectLater(
    remove(draft.revision),
    throwsA(
      predicate<Object>(
        (error) => problemKey(error) == 'error.wiki_draft_changed',
      ),
    ),
  );
  await remove(saved.revision);
  final remaining = await phone.api.getMyWikiWorkspace(school: 'east');
  expect(remaining.items.map((w) => w.draftId), isNot(contains(draft.id)));
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  HttpOverrides.global =
      null; // Allow real sockets only in this isolated test process.
  test('PG18 + Go + testoidc: browser, rotation, upload, moderation, remote logout', () async {
    final child = await Process.start('go', [
      'run',
      './e2e/miniprogram',
    ], workingDirectory: '../..');
    final log = child.stderr.transform(utf8.decoder).join();
    addTearDown(() async {
      await child.stdin.close();
      expect(await child.exitCode, 0, reason: await log);
    });
    final origin = await child.stdout
        .transform(utf8.decoder)
        .transform(const LineSplitter())
        .firstWhere((line) => line.startsWith('http://127.0.0.1:'));
    final browser = TestBrowser();
    SessionController device(MemoryVault vault) {
      final container = ProviderContainer(
        overrides: [
          sessionProvider.overrideWith(
            () => SessionController(
              schoolStore: MemorySchools(),
              origin: origin,
              vault: vault,
              browser: browser,
              receiver: browser,
            ),
          ),
        ],
      );
      addTearDown(container.dispose);
      return container.read(sessionProvider.notifier);
    }

    Future<void> signIn(SessionController client) async {
      await client.beginOidc();
      expect(browser.opened.queryParameters['code_challenge_method'], 'S256');
      final callback = await authorize(browser.opened);
      await client.finishOidc(callback);
      expect(client.user, isNotNull);
      if (client.user!.consentRequired) {
        final terms = await client.api.consents();
        await client.api.acceptTerms(
          body: AcceptInputBody(
            documents: [
              for (final d in terms.documents)
                AcceptConsentItem(
                  documentKey: d.documentKey,
                  version: d.version,
                ),
            ],
          ),
        );
        await client.recheck();
      }
    }

    final vault = MemoryVault();
    final phone = device(vault);
    final admin = device(MemoryVault());
    await signIn(phone);
    final first = RefreshInputBody(refreshToken: vault.value!);
    final rotated = await phone.api.refreshTokenSession(body: first);
    expect(rotated.refreshToken, isNot(first.refreshToken));
    phone.http.access = rotated.accessToken;
    expect((await phone.api.session()).id, phone.user!.id);
    final unauthorized = throwsA(predicate<Object>((e) => statusOf(e) == 401));
    await expectLater(phone.api.refreshTokenSession(body: first), unauthorized);
    await expectLater(
      phone.api.refreshTokenSession(
        body: RefreshInputBody(refreshToken: rotated.refreshToken),
      ),
      unauthorized,
    );
    await expectLater(phone.api.session(), unauthorized);
    expect(phone.user, isNull);
    expect(vault.value, isNull);
    await signIn(phone);
    final profile = await phone.api.myProfile();
    final patch = ProfileInputBody(
      expectedRevision: profile.profileRevision,
      bio: 'Native profile update',
    );
    final updated = await phone.api.updateProfile(body: patch);
    expect(updated.profileRevision, greaterThan(profile.profileRevision));
    await expectLater(
      phone.api.updateProfile(body: patch),
      throwsA(predicate<Object>((e) => statusOf(e) == 409)),
    );
    expect(
      (await phone.api.myProfile()).profileRevision,
      updated.profileRevision,
    );
    await admin.local('admin', 'demo-admin');
    if (admin.user!.consentRequired) {
      final terms = await admin.api.consents();
      await admin.api.acceptTerms(
        body: AcceptInputBody(
          documents: [
            for (final d in terms.documents)
              AcceptConsentItem(documentKey: d.documentKey, version: d.version),
          ],
        ),
      );
      await admin.recheck();
    }
    await admin.api.updatePolicy(
      key: 'community.posting',
      idempotencyKey: nonce(),
      body: const Change(
        school: 'east',
        expectedRevision: 0,
        value: {'moderation': 'pending'},
      ),
    );
    await phone.loadSchools();
    expect(phone.schools.map((s) => s.slug), contains('east'));
    final access = phone.http.access, refresh = vault.value;
    final epoch = phone.sessionEpoch;
    await phone.chooseSchool('west');
    final westEpoch = phone.schoolEpoch;
    final westCourses = await phone.api.listSchoolCourses(school: 'west');
    expect(westCourses.items, isNotEmpty);
    final beforeSwitch = phone.http.cacheSize;
    await phone.chooseSchool('east');
    expect(phone.schoolEpoch, westEpoch + 1);
    expect(phone.http.cacheSize, lessThan(beforeSwitch));
    expect(
      (await phone.api.listSchoolCourses(school: 'east')).items.first.id,
      isNot(westCourses.items.first.id),
    );
    expect(
      (await phone.api.myProfile()).preferredSchool,
      profile.preferredSchool,
    );
    expect(phone.http.access, access);
    expect(vault.value, refresh);
    expect(phone.sessionEpoch, epoch);
    expect((await phone.api.session()).id, phone.user!.id);
    expect((await phone.api.listMyDeveloperApps()).items, isEmpty);
    await checkDraft(phone, admin);
    phone.capabilities = (await phone.api.capabilities()).enabled!;
    await phone.refreshUnread();
    expect(
      phone.unreadCount.value,
      (await phone.api.getNotificationUnreadCount()).count,
    );
    final data = Uint8List(chunkBytes + 7)..fillRange(0, chunkBytes + 7, 97);
    final offsets = <int>[];
    final asset = await phone.http.upload(
      (name: 'notes.txt', size: data.length, bytes: Stream.value(data)),
      CreateUploadBodyPurpose.resourceFile,
      progress: offsets.add,
    );
    expect(asset, isNotEmpty);
    expect(offsets, [chunkBytes, chunkBytes + 7]);
    final post = await phone.api.createCommunityPost(
      school: 'east',
      idempotencyKey: nonce(),
      body: const NewPost(
        zone: NewPostZone.square,
        channel: 'campus',
        title: 'Native',
        body: 'Synthetic post',
        anonymous: true,
      ),
    );
    expect(post.state, 'pending');
    final tasks = await admin.api.listModerationTasks(
      school: 'east',
      targetId: post.id,
      state: ListModerationTasksState.waiting,
    );
    final task = await admin.api.getModerationTask(id: tasks.items.single.id);
    final receipt = await admin.api.decideModerationTask(
      id: task.id,
      idempotencyKey: nonce(),
      body: DecideInputBody(
        action: DecideInputBodyAction.approve,
        expectedRevision: task.revision,
      ),
    );
    expect(receipt.targetState, 'published');
    final direct = await admin.api.moderateCommunityPost(
      id: post.id,
      idempotencyKey: nonce(),
      body: CommunityModeration(
        action: CommunityModerationAction.fromJson('pin'),
        expectedRevision: receipt.targetRevision,
      ),
    );
    expect(direct.revision, greaterThan(receipt.targetRevision));
    final author = await admin.api.revealCommunityPostAuthor(
      id: post.id,
      body: const ReasonInput(reason: 'test'),
    );
    expect(author.userId, phone.user!.id);
    final published = await phone.api.getCommunityPost(
      shortCode: post.shortCode,
    ) as CommunityPostObject;
    expect(published.pinned, isTrue);
    expect(published.author, isNull);
    expect(
      (await phone.api.listSchools())!.any((s) => s.slug == 'east'),
      isTrue,
    );
    final course = (await phone.api.listSchoolCourses(school: 'east'))
        .items
        .first;
    expect(
      (await phone.api.getCourseByShortCode(shortCode: course.shortCode))
          .course
          .id,
      course.id,
    );
    await phone.api.recordCourseVisit(
      school: 'east',
      shortCode: course.shortCode,
      idempotencyKey: nonce(),
    );
    expect((await phone.api.listRecentCourses())!.first.courseId, course.id);
    final comparisons = await phone.api.getReviewSummaries(
      school: 'east',
      targetKind: GetReviewSummariesTargetKind.course,
      ids: course.id,
    );
    expect(comparisons.items.single.targetId, course.id);
    await phone.api.clearRecentCourses();
    expect(await phone.api.listRecentCourses(), isEmpty);
    expect(
      (await phone.api.listCourseTeacherNotes(
        school: 'east',
        shortCode: course.shortCode,
      )).canEdit,
      isFalse,
    );
    final projection = await phone.api.getMyNextClassDay(school: 'east');
    for (final lesson in [
      ...projection.todayItems,
      ...projection.tomorrowItems,
      ...projection.items,
    ]) {
      expect(lesson.courseShortCode, matches(RegExp(r'^[1-9]\d{9}$')));
    }
    await phone.api.listMyOAuthGrants();
    await phone.api.listMyReviewVotes();
    await phone.api.exportFavorites();
    final fileBytes = utf8.encode('Synthetic ticket document');
    final attachment = await phone.http.upload((
      name: 'ticket.txt',
      size: fileBytes.length,
      bytes: Stream.value(fileBytes),
    ), CreateUploadBodyPurpose.feedbackAttachment);
    final feedback = await phone.api.createFeedbackTicket(
      idempotencyKey: nonce(),
      body: CreateFeedbackTicketRequest(
        category: CreateFeedbackTicketRequestCategory.suggestion,
        subject: 'Native ticket',
        body: 'Test feedback',
        mediaAssetIds: [attachment],
      ),
    );
    await phone.api.appendMyFeedbackMessage(
      id: feedback.id,
      idempotencyKey: nonce(),
      body: const AppendMyFeedbackMessageRequest(body: 'Test reply'),
    );
    final thread = await phone.api.getMyFeedbackTicket(id: feedback.id);
    expect(thread.messages, hasLength(2));
    final ticketFile = thread.messages.expand((m) => m.attachments).single;
    final path = BinaryEndpoint.downloadAdminFeedbackAttachment.template
        .replaceFirst('{id}', feedback.id)
        .replaceFirst('{att_id}', ticketFile.id);
    final documents = _Documents();
    await admin.http.download(
      path,
      ticketFile.mimeType,
      documents,
      userAction: UserExport(),
    );
    expect(documents.bytes, fileBytes);
    expect(
      (await phone.api.listMyFeedbackTickets()).items.first.id,
      feedback.id,
    );
    final composer = await phone.api.getReviewComposer(
      school: 'east',
      targetKind: GetReviewComposerTargetKind.course,
      targetId: course.id,
    );
    expect(composer.targetId, course.id);
    expect(
      composer.termTeacherIds.keys,
      unorderedEquals(composer.terms.map((term) => term.id)),
    );
    final teachers = await phone.api.listSchoolTeachers(school: 'east');
    final mentor = await phone.api.createReview(
      school: 'east',
      idempotencyKey: nonce(),
      body: NewReview(
        kind: NewReviewKind.mentor,
        targetKind: NewReviewTargetKind.teacher,
        targetId: teachers.items.first.id,
        body: 'Native mentoring review',
      ),
    );
    expect(mentor.kind, ReviewKind.mentor);
    expect(mentor.termId, isNull);
    expect(mentor.ratings, isNull);
    expect(mentor.assessmentMethod, isNull);
    final mentorDetail = await phone.api.getReview(shortCode: mentor.shortCode);
    expect(mentorDetail.folded, isFalse);
    expect(mentorDetail.lowScoreFoldThreshold, -10);
    expect(mentorDetail.canTeacherReply, isFalse);
    expect(mentorDetail.showTeacherBadge, isFalse);
    expect(mentorDetail.teacherDepartment, isNull);
    expect(mentorDetail.teacherGender, isNull);
    Future<ActionResult> act(
      ReviewActionAction action,
      int revision, {
      EditReview? input,
    }) => phone.api.actOnReview(
      shortCode: mentor.shortCode,
      idempotencyKey: nonce(),
      body: ReviewAction(
        action: action,
        expectedRevision: revision,
        input: input,
      ),
    );
    final withdrawn = await act(ReviewActionAction.withdraw, mentor.revision);
    expect(
      (await phone.api.getMyReview(id: mentor.id)).state,
      ReviewState.withdrawn,
    );
    final saved = await act(
      ReviewActionAction.saveWithdrawn,
      withdrawn.revision,
      input: const EditReview(body: 'Updated mentoring review'),
    );
    expect(
      (await phone.api.getMyReview(id: mentor.id)).body,
      'Updated mentoring review',
    );
    await act(ReviewActionAction.republish, saved.revision);
    expect(
      (await phone.api.getMyReview(id: mentor.id)).state,
      ReviewState.published,
    );
    await admin.api.voteReview(
      shortCode: mentor.shortCode,
      body: VoteInputBody(vote: VoteInputBodyVote.fromJson(1)),
    );
    expect(
      (await admin.api.listMyReviewVotes()).items.first.reviewId,
      mentor.id,
    );
    await admin.api.voteReview(
      shortCode: mentor.shortCode,
      body: VoteInputBody(vote: VoteInputBodyVote.fromJson(0)),
    );
    await phone.api.listReviews(school: 'east');
    await phone.api.listReviewDrafts();
    await phone.api.listFavoriteFolders();
    await phone.api.listNotifications();
    await phone.api.getNotificationPreferences();
    final created = await phone.api.createGroup(
      school: 'east',
      idempotencyKey: nonce(),
      body: const CreateGroupBody(
        kind: CreateGroupBodyKind.study,
        name: 'Native test group',
        joinMode: CreateGroupBodyJoinMode.approval,
        visibility: CreateGroupBodyVisibility.school,
      ),
    );
    expect((await phone.api.getGroup(id: created.shortCode)).id, created.id);
    const slug = 'upload-license';
    const reason = 'Synthetic upload license for native tests';
    final draft = await admin.api.createAdminLegalDraft(
      slug: slug,
      idempotencyKey: nonce(),
      body: CreateAdminLegalDraftRequest(
        version: 'native-1',
        reason: reason,
        effectiveDate: '2026-02-01',
        translations: {
          for (final locale in dictionaries.keys)
            locale.toLanguageTag(): LocaleContent(
              title: 'Native test license',
              markdown: 'Synthetic test document ($locale)',
            ),
        },
      ),
    );
    final preview = await admin.api.previewAdminLegalVersion(
      slug: slug,
      version: draft.version,
    );
    expect(preview.readyToPublish, isTrue);
    await admin.api.publishAdminLegalVersion(
      slug: slug,
      version: draft.version,
      body: PublishAdminLegalVersionRequest(
        expectedRevision: draft.revision,
        publicationDigest: preview.publicationDigest,
        reason: reason,
      ),
    );
    final meta = await phone.api.resourceMeta(school: 'east');
    final license = meta.uploadLicense!;
    expect(license.version, draft.version);
    expect(license.digest, preview.publicationDigest);
    final resource = await phone.api.createResource(
      school: 'east',
      idempotencyKey: nonce(),
      body: Edit(
        categoryId: meta.categories.firstWhere((e) => e.slug == 'slides').id!,
        courseId: course.id,
        title: 'Native notes',
        mediaAssetIds: [asset],
        originKind: EditOriginKind.original,
        uploadLicenseVersion: license.version,
        uploadLicenseDigest: license.digest,
      ),
    );
    await phone.api.submitResource(
      id: resource.id,
      idempotencyKey: nonce(),
      body: ExpectedRevision(expectedRevision: resource.revision),
    );
    final mine = (await phone.api.myResources(shortCode: resource.shortCode))
        .items
        .first;
    if (mine.state != 'published') {
      final queue = await admin.api.listModerationTasks(
        targetId: resource.id,
        state: ListModerationTasksState.waiting,
      );
      final item = queue.items.single;
      await admin.api.decideModerationTask(
        id: item.id,
        idempotencyKey: nonce(),
        body: DecideInputBody(
          action: DecideInputBodyAction.approve,
          expectedRevision: item.revision,
        ),
      );
    }
    final detail = await phone.api.resourceDetail(id: resource.shortCode);
    expect(detail.access, ResourceAccess.public);
    expect(detail.version.access, VersionAccess.public);
    final file = detail.version.files.single;
    final ticket = await phone.api.createResourceFileDownloadTicket(
      shortCode: resource.shortCode,
      fileId: file.id,
      school: detail.school,
    );
    final download = _Documents();
    await phone.http.download(
      ticket.downloadPath,
      file.mimeType,
      download,
      userAction: UserExport(),
    );
    expect(download.bytes, data);
    final other = device(MemoryVault());
    await signIn(other);
    expect(other.user!.id, phone.user!.id);
    final session = (await phone.api.listMySessions())!.singleWhere(
      (s) => s.current,
    );
    await phone.api.myProfile();
    expect(phone.http.cacheSize, greaterThan(0));
    await other.api.revokeMySession(id: session.id);
    final before = phone.sessionEpoch;
    final cleared = phone.navigation.value;
    phone.didChangeAppLifecycleState(AppLifecycleState.resumed);
    for (var i = 0; i < 100 && phone.navigation.value == cleared; i++) {
      await Future<void>.delayed(const Duration(milliseconds: 50));
    }
    expect(phone.user, isNull);
    expect(phone.sessionEpoch, greaterThan(before));
    expect(phone.http.cacheSize, 0);
    expect(vault.value, isNull);
  }, timeout: const Timeout(Duration(minutes: 2)));
}
